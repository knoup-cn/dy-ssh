#!/usr/bin/env python3
"""Local development host for the real plugin UI/RPC (not a production server)."""
import argparse, base64, http.server, json, os, pathlib, secrets, subprocess, tempfile, threading
root=pathlib.Path(__file__).resolve().parents[1]
os.environ.setdefault("GOCACHE", "/tmp/dockyard-ssh-go-cache")
p=argparse.ArgumentParser();p.add_argument('--port',type=int,default=4173);a=p.parse_args()
with tempfile.TemporaryDirectory() as tmp:
    binary=pathlib.Path(tmp)/'dockyard-ssh'
    subprocess.run(['go','build','-buildvcs=false','-o',str(binary),'.'],cwd=root,check=True)
    proc=subprocess.Popen([str(binary)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,env=dict(os.environ,DOCKYARD_PLUGIN_DATA_DIR=tmp))
    lock=threading.Lock(); token=secrets.token_hex(24)
    def rpc(method,params=None):
        with lock:
            proc.stdin.write(json.dumps({'jsonrpc':'2.0','id':1,'method':method,'params':params})+'\n');proc.stdin.flush()
            return json.loads(proc.stdout.readline())
    html='''<!doctype html><html><body style="margin:0"><iframe style="display:block;width:100%;height:100vh;border:0" sandbox="allow-scripts allow-downloads allow-forms" src="/ui/index.html"></iframe><script>
const f=document.querySelector('iframe'),token=TOKEN,protocol='dockyard-ui/1';f.onload=()=>f.contentWindow.postMessage({type:'dockyard:init',token,protocol},'*');
window.addEventListener('message',async e=>{const m=e.data;if(e.source!==f.contentWindow||m.token!==token||m.protocol!==protocol)return;
if(m.type==='dockyard:rpc-request'){const r=await fetch('/rpc',{method:'POST',headers:{'Content-Type':'application/json','X-Preview-Token':token},body:JSON.stringify({method:m.method,params:m.params})}).then(r=>r.json());f.contentWindow.postMessage({type:r.error?'dockyard:rpc-error':'dockyard:rpc-response',id:m.id,token,protocol,result:r.result,error:r.error},'*')}
else if(m.type==='dockyard:clipboard-request'){f.contentWindow.postMessage({type:'dockyard:clipboard-response',id:m.id,token,protocol,result:null},'*')}
else if(m.type==='dockyard:dialog-request'){f.contentWindow.postMessage({type:'dockyard:dialog-response',id:m.id,token,protocol,result:null},'*')}
});</script></body></html>'''.replace('TOKEN',json.dumps(token))
    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path=='/':b=html.encode();ctype='text/html'
            elif self.path.startswith('/ui/'):
                r=rpc('ui.read',{'path':self.path[4:]})
                if 'error' in r:self.send_error(404);return
                b=base64.b64decode(r['result']['content_base64']);ctype=r['result']['content_type']
            else:self.send_error(404);return
            self.send_response(200);self.send_header('Content-Type',ctype);self.end_headers();self.wfile.write(b)
        def do_POST(self):
            if self.headers.get('X-Preview-Token')!=token:self.send_error(403);return
            v=json.loads(self.rfile.read(int(self.headers['Content-Length'])))
            # Preview never launches external applications.
            if v['method'] in ('ssh.open','ssh.openWSL'):r={'error':{'code':-32001,'message':'预览环境禁止启动外部终端'}}
            else:r=rpc(v['method'],v.get('params'))
            self.send_response(200);self.send_header('Content-Type','application/json');self.end_headers();self.wfile.write(json.dumps(r).encode())
    print(f'Preview http://127.0.0.1:{a.port}',flush=True)
    try:http.server.ThreadingHTTPServer(('127.0.0.1',a.port),Handler).serve_forever()
    finally:proc.stdin.close();proc.wait(timeout=5)
