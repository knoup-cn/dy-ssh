package plugin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// JSONRPCVersion 是协议版本号。
const JSONRPCVersion = "2.0"

// 保留方法名。
const (
	// MethodPing 是宿主/插件内置的连通性检查方法。
	MethodPing = "rpc.ping"
	// MethodCancel 是宿主 → 插件的取消通知/请求，用于取消正在执行或流式输出中的调用。
	MethodCancel = "rpc.cancel"
	// MethodStreamDelta 是插件 → 宿主的流式增量通知方法。
	MethodStreamDelta = "stream.delta"
	// MethodStreamEnd 是插件 → 宿主的流式结束通知方法（可选，最终响应仍按请求 id 返回）。
	MethodStreamEnd = "stream.end"
)

// JSON-RPC 2.0 标准错误码，以及 Dockyard 扩展错误码。
const (
	ErrCodeParse          = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternal       = -32603

	ErrCodePlugin          = -32000 // 插件业务错误（由插件 Handler 返回）
	ErrCodeBusy            = -32002 // 并发或 pending 超过上限
	ErrCodeMessageTooLarge = -32003 // 单行消息超过大小上限
	ErrCodeCanceled        = -32005 // 调用被取消或超时（宿主桥接层使用）
	ErrCodeTransport       = -32099 // 客户端内部使用：子进程通道不可用
)

// 默认流量控制参数，可由 Server/Client 的 Set 方法覆盖。
const (
	DefaultMaxMessageBytes       = 8 << 20 // 8 MiB
	DefaultMaxPending            = 128
	DefaultMaxConcurrentHandlers = 64
	DefaultStreamBuffer          = 64
)

// ErrTransport 标记传输通道层面的错误（连接断开、写入失败、超限等）。
// 业务错误、取消与超时不属于传输错误。
var ErrTransport = errors.New("transport error")

// ErrMessageTooLarge 表示单行消息超过配置的大小上限。
var ErrMessageTooLarge = errors.New("message too large")

// TransportError 包装传输层错误，便于 Manager 区分是否需要丢弃插件进程。
type TransportError struct{ Err error }

func (e *TransportError) Error() string {
	if e == nil || e.Err == nil {
		return ErrTransport.Error()
	}
	return e.Err.Error()
}

func (e *TransportError) Unwrap() error { return e.Err }

func (e *TransportError) Is(target error) bool { return target == ErrTransport }

func transportErrorf(format string, args ...any) error {
	return &TransportError{Err: fmt.Errorf(format, args...)}
}

// IsTransportError 判断错误是否属于传输层错误。
func IsTransportError(err error) bool {
	return errors.Is(err, ErrTransport)
}

// Request 是 JSON-RPC 请求。StreamID 是可选扩展字段，用于请求流式增量通知；
// 不支持流式的旧插件会忽略该字段并照常返回最终结果。
type Request struct {
	JSONRPC  string          `json:"jsonrpc"`
	ID       json.RawMessage `json:"id,omitempty"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params,omitempty"`
	StreamID string          `json:"stream_id,omitempty"`
}

// Response 是 JSON-RPC 响应。
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Notification 是 JSON-RPC 2.0 通知（无 id）。
type Notification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// StreamDeltaParams 是 stream.delta 通知的参数。
type StreamDeltaParams struct {
	StreamID string          `json:"stream_id"`
	Seq      int64           `json:"seq"`
	Data     json.RawMessage `json:"data"`
}

// StreamEndParams 是 stream.end 通知的参数。
type StreamEndParams struct {
	StreamID string `json:"stream_id"`
	Error    *Error `json:"error,omitempty"`
}

// CancelParams 是 rpc.cancel 的参数；可按请求 id 或 stream_id 取消。
type CancelParams struct {
	ID       json.RawMessage `json:"id,omitempty"`
	StreamID string          `json:"stream_id,omitempty"`
	Reason   string          `json:"reason,omitempty"`
}

// Error 同时是 JSON-RPC error 对象和 Go error。
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Data != nil {
		return fmt.Sprintf("%s (code %d, data=%v)", e.Message, e.Code, e.Data)
	}
	return fmt.Sprintf("%s (code %d)", e.Message, e.Code)
}

// Errorf 创建带错误码的 *Error。
func Errorf(code int, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// InvalidParamsf 创建参数错误（-32602）。
func InvalidParamsf(format string, args ...any) *Error {
	return Errorf(ErrCodeInvalidParams, format, args...)
}

// PluginErrorf 创建插件业务错误（-32000）。
func PluginErrorf(format string, args ...any) *Error {
	return Errorf(ErrCodePlugin, format, args...)
}

// Handler 处理一个插件方法。params 为原始 JSON（可能为空），返回结果会被序列化为
// JSON-RPC result。返回 *Error 可以指定错误码，其他 error 会被映射为 ErrCodePlugin。
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

type serverCtxKey struct{}
type streamCtxKey struct{}

type streamState struct {
	server   *Server
	streamID string
	seq      atomic.Int64
}

// StreamID 返回当前请求关联的 stream_id；非流式请求返回空字符串。
func StreamID(ctx context.Context) string {
	st, _ := ctx.Value(streamCtxKey{}).(*streamState)
	if st == nil {
		return ""
	}
	return st.streamID
}

// StreamDelta 通过当前请求的 stream 发送一条 stream.delta 增量通知。
// 未以 stream_id 发起请求时返回错误。
func StreamDelta(ctx context.Context, data any) error {
	st, _ := ctx.Value(streamCtxKey{}).(*streamState)
	if st == nil || st.server == nil {
		return errors.New("current request is not streaming")
	}
	return st.server.writeStreamDelta(st, data)
}

// StreamEnd 通过当前请求的 stream 发送一条可选的 stream.end 结束通知。
func StreamEnd(ctx context.Context, callErr error) error {
	st, _ := ctx.Value(streamCtxKey{}).(*streamState)
	if st == nil || st.server == nil {
		return errors.New("current request is not streaming")
	}
	params := StreamEndParams{StreamID: st.streamID}
	if callErr != nil {
		var rpcErr *Error
		if errors.As(callErr, &rpcErr) {
			params.Error = rpcErr
		} else {
			params.Error = Errorf(ErrCodePlugin, "%s", callErr.Error())
		}
	}
	return st.server.writeNotification(MethodStreamEnd, params)
}

// Server 在 io.Reader/io.Writer 上以「一行一条 JSON」的方式提供 JSON-RPC 服务。
// 多个请求会被并发处理，响应写入按行串行化。
type Server struct {
	in  io.Reader
	out io.Writer

	writeMu sync.Mutex

	mu      sync.RWMutex
	methods map[string]Handler

	maxMessageBytes int
	slots           chan struct{}

	inflightMu sync.Mutex
	inflight   map[string]context.CancelFunc
	streams    map[string]context.CancelFunc
}

// NewServer 创建服务端，并注册内置的 rpc.ping 与 rpc.cancel 方法。
func NewServer(in io.Reader, out io.Writer) *Server {
	s := &Server{
		in:              in,
		out:             out,
		methods:         make(map[string]Handler),
		maxMessageBytes: DefaultMaxMessageBytes,
		slots:           make(chan struct{}, DefaultMaxConcurrentHandlers),
		inflight:        make(map[string]context.CancelFunc),
		streams:         make(map[string]context.CancelFunc),
	}
	s.Handle(MethodPing, func(context.Context, json.RawMessage) (any, error) {
		return map[string]any{"pong": true}, nil
	})
	s.Handle(MethodCancel, s.handleCancel)
	return s
}

// SetMaxMessageBytes 设置单行消息大小上限；<=0 表示使用默认值。
func (s *Server) SetMaxMessageBytes(n int) {
	if n <= 0 {
		n = DefaultMaxMessageBytes
	}
	s.maxMessageBytes = n
}

// SetMaxConcurrentHandlers 设置并发 Handler 上限；<=0 表示使用默认值。
func (s *Server) SetMaxConcurrentHandlers(n int) {
	if n <= 0 {
		n = DefaultMaxConcurrentHandlers
	}
	s.slots = make(chan struct{}, n)
}

// Handle 注册方法处理器。重复注册会覆盖之前的处理器。
func (s *Server) Handle(method string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h == nil {
		delete(s.methods, method)
		return
	}
	s.methods[method] = h
}

func (s *Server) handler(method string) Handler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.methods[method]
}

// Notify 向对端发送一条 JSON-RPC 2.0 通知（无 id）。
func (s *Server) Notify(method string, params any) error {
	if strings.TrimSpace(method) == "" {
		return errors.New("notify: method is required")
	}
	var raw json.RawMessage
	switch p := params.(type) {
	case nil:
		raw = json.RawMessage("null")
	case json.RawMessage:
		if len(p) == 0 {
			raw = json.RawMessage("null")
		} else {
			raw = p
		}
	default:
		b, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("encode notification %s params: %w", method, err)
		}
		raw = b
	}
	return s.writeNotification(method, raw)
}

// Notify 通过上下文中的服务端发送通知；ctx 由 Server 在调用 Handler 时注入。
func Notify(ctx context.Context, method string, params any) error {
	s, _ := ctx.Value(serverCtxKey{}).(*Server)
	if s == nil {
		return errors.New("notify: server not found in context")
	}
	return s.Notify(method, params)
}

func (s *Server) writeStreamDelta(st *streamState, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode stream delta: %w", err)
	}
	params := StreamDeltaParams{
		StreamID: st.streamID,
		Seq:      st.seq.Add(1),
		Data:     raw,
	}
	return s.writeNotification(MethodStreamDelta, params)
}

func (s *Server) writeNotification(method string, params any) error {
	var raw json.RawMessage
	switch p := params.(type) {
	case json.RawMessage:
		if len(p) == 0 {
			raw = json.RawMessage("null")
		} else {
			raw = p
		}
	default:
		b, err := json.Marshal(p)
		if err != nil {
			return fmt.Errorf("encode notification %s params: %w", method, err)
		}
		raw = b
	}
	line, err := json.Marshal(&Notification{JSONRPC: JSONRPCVersion, Method: method, Params: raw})
	if err != nil {
		return fmt.Errorf("encode notification %s: %w", method, err)
	}
	if s.maxMessageBytes > 0 && len(line)+1 > s.maxMessageBytes {
		return fmt.Errorf("notification %s: %w (%d bytes > %d)", method, ErrMessageTooLarge, len(line)+1, s.maxMessageBytes)
	}
	line = append(line, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = s.out.Write(line)
	return err
}

// Serve 持续读取请求直到输入 EOF 或读取出错；ctx 取消会传递给正在执行的 Handler。
func (s *Server) Serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()

	r := bufio.NewReader(s.in)
	for {
		line, err := readLineLimited(r, s.maxMessageBytes)
		if errors.Is(err, ErrMessageTooLarge) {
			s.writeResponse(&Response{
				JSONRPC: JSONRPCVersion,
				ID:      json.RawMessage("null"),
				Error:   Errorf(ErrCodeMessageTooLarge, "message exceeds max size %d bytes", s.maxMessageBytes),
			})
		} else if len(bytes.TrimSpace(line)) > 0 {
			reqLine := append([]byte(nil), line...)
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.handleLine(ctx, reqLine)
			}()
		}
		if err != nil {
			if errors.Is(err, ErrMessageTooLarge) {
				continue
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func readLineLimited(r *bufio.Reader, limit int) ([]byte, error) {
	if limit <= 0 {
		limit = DefaultMaxMessageBytes
	}
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(buf)+len(frag) > limit {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = r.ReadSlice('\n')
			}
			return nil, ErrMessageTooLarge
		}
		buf = append(buf, frag...)
		if err == nil {
			return buf, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if len(buf) > 0 && errors.Is(err, io.EOF) {
			return buf, io.EOF
		}
		return buf, err
	}
}

func canonicalID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	return trimmed
}

func (s *Server) registerInflight(id string, cancel context.CancelFunc) {
	if id == "" {
		return
	}
	s.inflightMu.Lock()
	s.inflight[id] = cancel
	s.inflightMu.Unlock()
}

func (s *Server) unregisterInflight(id string) {
	if id == "" {
		return
	}
	s.inflightMu.Lock()
	delete(s.inflight, id)
	s.inflightMu.Unlock()
}

func (s *Server) registerStream(streamID string, cancel context.CancelFunc) {
	if streamID == "" {
		return
	}
	s.inflightMu.Lock()
	s.streams[streamID] = cancel
	s.inflightMu.Unlock()
}

func (s *Server) unregisterStream(streamID string) {
	if streamID == "" {
		return
	}
	s.inflightMu.Lock()
	delete(s.streams, streamID)
	s.inflightMu.Unlock()
}

func (s *Server) handleCancel(_ context.Context, raw json.RawMessage) (any, error) {
	var params CancelParams
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && string(trimmed) != "null" {
		if err := json.Unmarshal(trimmed, &params); err != nil {
			return nil, InvalidParamsf("invalid rpc.cancel params: %v", err)
		}
	}
	cancelled := false
	if id := canonicalID(params.ID); id != "" {
		s.inflightMu.Lock()
		cancel := s.inflight[id]
		s.inflightMu.Unlock()
		if cancel != nil {
			cancel()
			cancelled = true
		}
	}
	if params.StreamID != "" {
		s.inflightMu.Lock()
		cancel := s.streams[params.StreamID]
		s.inflightMu.Unlock()
		if cancel != nil {
			cancel()
			cancelled = true
		}
	}
	return map[string]any{"cancelled": cancelled}, nil
}

func (s *Server) handleLine(ctx context.Context, line []byte) {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		s.writeResponse(&Response{
			JSONRPC: JSONRPCVersion,
			ID:      json.RawMessage("null"),
			Error:   Errorf(ErrCodeParse, "parse error: %v", err),
		})
		return
	}
	notification := len(req.ID) == 0 || string(bytes.TrimSpace(req.ID)) == "null"
	if req.JSONRPC != JSONRPCVersion || req.Method == "" {
		if !notification {
			s.writeResponse(&Response{
				JSONRPC: JSONRPCVersion,
				ID:      req.ID,
				Error:   Errorf(ErrCodeInvalidRequest, "invalid request"),
			})
		}
		return
	}

	h := s.handler(req.Method)
	if h == nil {
		if !notification {
			s.writeResponse(&Response{
				JSONRPC: JSONRPCVersion,
				ID:      req.ID,
				Error:   Errorf(ErrCodeMethodNotFound, "method not found: %s", req.Method),
			})
		}
		return
	}

	if req.Method != MethodCancel {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			if !notification {
				s.writeResponse(&Response{
					JSONRPC: JSONRPCVersion,
					ID:      req.ID,
					Error:   Errorf(ErrCodeBusy, "server busy: too many concurrent requests"),
				})
			}
			return
		}
	}

	reqCtx := ctx
	var cancelReq context.CancelFunc
	if reqCtx != nil {
		reqCtx = context.WithValue(reqCtx, serverCtxKey{}, s)
	}
	idKey := ""
	if !notification {
		idKey = canonicalID(req.ID)
	}
	if !notification || req.StreamID != "" {
		reqCtx, cancelReq = context.WithCancel(reqCtx)
		defer cancelReq()
		s.registerInflight(idKey, cancelReq)
		defer s.unregisterInflight(idKey)
		s.registerStream(req.StreamID, cancelReq)
		defer s.unregisterStream(req.StreamID)
	}
	if req.StreamID != "" {
		reqCtx = context.WithValue(reqCtx, streamCtxKey{}, &streamState{server: s, streamID: req.StreamID})
	}

	res, err := s.invoke(reqCtx, h, req.Params)
	if notification {
		return
	}
	if err != nil {
		var rpcErr *Error
		if !errors.As(err, &rpcErr) {
			rpcErr = Errorf(ErrCodePlugin, "%s", err.Error())
		}
		s.writeResponse(&Response{JSONRPC: JSONRPCVersion, ID: req.ID, Error: rpcErr})
		return
	}
	raw, merr := json.Marshal(res)
	if merr != nil {
		s.writeResponse(&Response{
			JSONRPC: JSONRPCVersion,
			ID:      req.ID,
			Error:   Errorf(ErrCodeInternal, "encode result: %v", merr),
		})
		return
	}
	if len(raw) == 0 {
		raw = json.RawMessage("null")
	}
	s.writeResponse(&Response{JSONRPC: JSONRPCVersion, ID: req.ID, Result: raw})
}

func (s *Server) invoke(ctx context.Context, h Handler, params json.RawMessage) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			res = nil
			err = Errorf(ErrCodeInternal, "handler panic: %v", r)
		}
	}()
	return h(ctx, params)
}

func (s *Server) writeResponse(resp *Response) {
	line, err := json.Marshal(resp)
	if err != nil {
		return
	}
	if s.maxMessageBytes > 0 && len(line)+1 > s.maxMessageBytes {
		line, err = json.Marshal(&Response{
			JSONRPC: JSONRPCVersion,
			ID:      resp.ID,
			Error:   Errorf(ErrCodeMessageTooLarge, "response exceeds max size %d bytes", s.maxMessageBytes),
		})
		if err != nil {
			return
		}
	}
	line = append(line, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = s.out.Write(line)
}

// CallOptions 控制一次调用是否启用流式增量，以及增量回调。
type CallOptions struct {
	StreamID string
	Stream   bool
	OnDelta  func(data json.RawMessage, seq int64)
}

type streamSubscription struct {
	mu       sync.Mutex
	closed   bool
	ch       chan StreamDeltaParams
	overflow bool
}

func (s *streamSubscription) send(p StreamDeltaParams) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.ch <- p:
	default:
		s.overflow = true
	}
}

func (s *streamSubscription) close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	s.mu.Unlock()
}

// Client 通过成对的 reader/writer 调用 JSON-RPC 方法。
type Client struct {
	in  io.Reader
	out io.Writer

	writeMu sync.Mutex
	nextID  atomic.Uint64

	mu       sync.Mutex
	pending  map[uint64]chan *Response
	streams  map[string]*streamSubscription
	closed   bool
	closeErr error
	done     chan struct{}

	maxMessageBytes int
	maxPending      int
	streamSeq       atomic.Uint64

	notifyMu      sync.RWMutex
	notifyHandler func(method string, params json.RawMessage)

	closeOnce sync.Once
}

// NewClient 创建客户端并启动后台读取循环。
func NewClient(in io.Reader, out io.Writer) *Client {
	c := &Client{
		in:              in,
		out:             out,
		pending:         make(map[uint64]chan *Response),
		streams:         make(map[string]*streamSubscription),
		done:            make(chan struct{}),
		maxMessageBytes: DefaultMaxMessageBytes,
		maxPending:      DefaultMaxPending,
	}
	go c.readLoop()
	return c
}

// SetMaxMessageBytes 设置单行消息大小上限；<=0 表示使用默认值。
func (c *Client) SetMaxMessageBytes(n int) {
	if n <= 0 {
		n = DefaultMaxMessageBytes
	}
	c.maxMessageBytes = n
}

// SetMaxPending 设置并发 pending 请求上限；<=0 表示使用默认值。
func (c *Client) SetMaxPending(n int) {
	if n <= 0 {
		n = DefaultMaxPending
	}
	c.mu.Lock()
	c.maxPending = n
	c.mu.Unlock()
}

// SetNotificationHandler 设置全局通知处理器（插件 → 宿主，无 id）。
// 处理器在读取循环中同步调用，必须尽快返回且不得阻塞。
func (c *Client) SetNotificationHandler(h func(method string, params json.RawMessage)) {
	c.notifyMu.Lock()
	c.notifyHandler = h
	c.notifyMu.Unlock()
}

type incomingMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

func (c *Client) readLoop() {
	r := bufio.NewReader(c.in)
	for {
		line, err := readLineLimited(r, c.maxMessageBytes)
		if len(bytes.TrimSpace(line)) > 0 {
			if jerr := c.dispatch(line); jerr != nil {
				c.shutdown(transportErrorf("decode message: %v", jerr))
				return
			}
		}
		if err != nil {
			if errors.Is(err, ErrMessageTooLarge) {
				c.shutdown(transportErrorf("incoming %w (max %d bytes)", ErrMessageTooLarge, c.maxMessageBytes))
			} else if errors.Is(err, io.EOF) {
				c.shutdown(transportErrorf("connection closed by peer"))
			} else {
				c.shutdown(transportErrorf("read message: %v", err))
			}
			return
		}
	}
}

func (c *Client) dispatch(line []byte) error {
	var msg incomingMessage
	if err := json.Unmarshal(line, &msg); err != nil {
		return err
	}
	if msg.Method != "" && canonicalID(msg.ID) == "" {
		c.handleNotification(msg.Method, msg.Params)
		return nil
	}
	var id uint64
	if len(msg.ID) > 0 && json.Unmarshal(msg.ID, &id) == nil {
		c.mu.Lock()
		ch := c.pending[id]
		if ch != nil {
			delete(c.pending, id)
		}
		c.mu.Unlock()
		if ch != nil {
			ch <- &Response{JSONRPC: msg.JSONRPC, ID: msg.ID, Result: msg.Result, Error: msg.Error}
		}
	}
	return nil
}

func (c *Client) handleNotification(method string, params json.RawMessage) {
	if method == MethodStreamDelta {
		var delta StreamDeltaParams
		if json.Unmarshal(params, &delta) == nil && delta.StreamID != "" {
			c.mu.Lock()
			sub := c.streams[delta.StreamID]
			c.mu.Unlock()
			if sub != nil {
				sub.send(delta)
			}
		}
	}
	c.notifyMu.RLock()
	h := c.notifyHandler
	c.notifyMu.RUnlock()
	if h != nil {
		h(method, append(json.RawMessage(nil), params...))
	}
}

func (c *Client) shutdown(err error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.closeErr = err
	c.pending = make(map[uint64]chan *Response)
	for _, sub := range c.streams {
		sub.close()
	}
	c.streams = make(map[string]*streamSubscription)
	close(c.done)
	c.mu.Unlock()
}

// Call 调用插件方法。result 非 nil 时会把 JSON result 解码进 result；params 为 nil
// 时发送 null。ctx 取消或超时只会放弃本次调用并尽力发送 rpc.cancel 通知，不会关闭底层连接。
func (c *Client) Call(ctx context.Context, method string, params any, result any) error {
	return c.CallWithOptions(ctx, method, params, result, CallOptions{})
}

// CallWithOptions 与 Call 类似，可启用流式增量通知并设置增量回调。
func (c *Client) CallWithOptions(ctx context.Context, method string, params any, result any, opts CallOptions) error {
	if method == "" {
		return InvalidParamsf("method is required")
	}
	var paramsRaw json.RawMessage
	switch p := params.(type) {
	case nil:
		paramsRaw = json.RawMessage("null")
	case json.RawMessage:
		if len(p) == 0 {
			paramsRaw = json.RawMessage("null")
		} else {
			paramsRaw = p
		}
	default:
		b, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("encode %s params: %w", method, err)
		}
		paramsRaw = b
	}

	id := c.nextID.Add(1)
	rawID := json.RawMessage(strconv.FormatUint(id, 10))
	streamID := opts.StreamID
	if opts.Stream && streamID == "" {
		streamID = "s-" + strconv.FormatUint(c.streamSeq.Add(1), 10)
	}
	req := Request{
		JSONRPC:  JSONRPCVersion,
		ID:       rawID,
		Method:   method,
		Params:   paramsRaw,
		StreamID: streamID,
	}
	line, err := json.Marshal(&req)
	if err != nil {
		return fmt.Errorf("encode %s request: %w", method, err)
	}
	if c.maxMessageBytes > 0 && len(line)+1 > c.maxMessageBytes {
		return Errorf(ErrCodeMessageTooLarge, "request %s exceeds max message size (%d bytes > %d)", method, len(line)+1, c.maxMessageBytes)
	}
	line = append(line, '\n')

	var sub *streamSubscription
	if streamID != "" {
		sub = &streamSubscription{ch: make(chan StreamDeltaParams, DefaultStreamBuffer)}
	}

	ch := make(chan *Response, 1)
	c.mu.Lock()
	if c.closed {
		closeErr := c.closeErr
		c.mu.Unlock()
		return transportErrorf("call %s: %w", method, closeErr)
	}
	if len(c.pending) >= c.maxPending {
		maxPending := c.maxPending
		c.mu.Unlock()
		return Errorf(ErrCodeBusy, "too many pending requests (%d)", maxPending)
	}
	c.pending[id] = ch
	if sub != nil {
		c.streams[streamID] = sub
	}
	c.mu.Unlock()

	var pumpDone chan struct{}
	if sub != nil && opts.OnDelta != nil {
		pumpDone = make(chan struct{})
		go func() {
			defer close(pumpDone)
			for delta := range sub.ch {
				opts.OnDelta(delta.Data, delta.Seq)
			}
		}()
	}

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			c.mu.Lock()
			delete(c.pending, id)
			if sub != nil && c.streams[streamID] == sub {
				delete(c.streams, streamID)
			}
			c.mu.Unlock()
			if sub != nil {
				sub.close()
			}
			if pumpDone != nil {
				<-pumpDone
			}
		})
	}

	c.writeMu.Lock()
	_, werr := c.out.Write(line)
	c.writeMu.Unlock()
	if werr != nil {
		cleanup()
		return transportErrorf("send %s request: %v", method, werr)
	}

	select {
	case resp := <-ch:
		cleanup()
		if resp.Error != nil {
			return resp.Error
		}
		if result != nil && len(resp.Result) > 0 && string(bytes.TrimSpace(resp.Result)) != "null" {
			if err := json.Unmarshal(resp.Result, result); err != nil {
				return fmt.Errorf("decode %s result: %w", method, err)
			}
		}
		return nil
	case <-c.done:
		cleanup()
		c.mu.Lock()
		closeErr := c.closeErr
		c.mu.Unlock()
		return transportErrorf("call %s: %w", method, closeErr)
	case <-ctx.Done():
		cleanup()
		c.sendCancel(rawID, streamID, ctx.Err().Error())
		return fmt.Errorf("call %s: %w", method, ctx.Err())
	}
}

func (c *Client) sendCancel(id json.RawMessage, streamID, reason string) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return
	}
	params, err := json.Marshal(CancelParams{ID: id, StreamID: streamID, Reason: reason})
	if err != nil {
		return
	}
	req := Request{
		JSONRPC: JSONRPCVersion,
		Method:  MethodCancel,
		Params:  params,
	}
	line, err := json.Marshal(&req)
	if err != nil {
		return
	}
	line = append(line, '\n')
	c.writeMu.Lock()
	_, _ = c.out.Write(line)
	c.writeMu.Unlock()
}

// Close 结束客户端并关闭底层实现了 io.Closer 的读写端。
func (c *Client) Close() error {
	var firstErr error
	c.closeOnce.Do(func() {
		c.shutdown(transportErrorf("client closed"))
		outCloser, outOK := c.out.(io.Closer)
		inCloser, inOK := c.in.(io.Closer)
		if outOK {
			if err := outCloser.Close(); err != nil {
				firstErr = err
			}
		}
		if inOK && !sameCloser(inCloser, outCloser) {
			if err := inCloser.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	})
	return firstErr
}

func sameCloser(a, b io.Closer) bool {
	if a == nil || b == nil {
		return false
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb || !ta.Comparable() {
		return false
	}
	return a == b
}

// Done 返回一个在连接关闭时关闭的 channel。
func (c *Client) Done() <-chan struct{} {
	return c.done
}
