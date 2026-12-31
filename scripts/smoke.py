#!/usr/bin/env python3
"""Verify the real stdio process, data persistence and UI assets without a desktop."""
import base64, json, os, pathlib, subprocess, tempfile
root = pathlib.Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory() as tmp:
    binary = pathlib.Path(tmp) / 'dockyard-ssh'
    subprocess.run(['go','build','-buildvcs=false','-o',str(binary),'.'], cwd=root, check=True)
    fake_ssh = pathlib.Path(tmp) / 'ssh'
    fake_ssh.write_text("#!/bin/sh\nexec /bin/sh -c 'stty -echo; printf READY\\n; read line; stty size; printf \"ANSWER:%s\\n\" \"$line\"; exit 7'\n")
    fake_ssh.chmod(0o700)
    env = dict(os.environ, DOCKYARD_PLUGIN_DATA_DIR=tmp, PATH=tmp + os.pathsep + os.environ['PATH'])
    def start():
        return subprocess.Popen([str(binary)], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=env)
    p = start()
    def rpc(method, params=None, id='request-1'):
        p.stdin.write(json.dumps({'jsonrpc':'2.0','id':id,'method':method,'params':params})+'\n');p.stdin.flush()
        r=json.loads(p.stdout.readline());assert r['id']==id, r
        return r
    assert not [c for c in rpc('ssh.list')['result'] if c.get('kind') != 'wsl']
    saved = rpc('ssh.save', {'name':'测试服务器','host':'localhost','user':'root','port':22})['result']
    assert any(c['id']==saved['id'] for c in rpc('ssh.list')['result'])
    assert rpc('ssh.save', {'name':'bad','host':'-oProxyCommand=bad'})['error']['code']==-32602
    assert rpc('ssh.save', [])['error']['code']==-32602
    assert rpc('ssh.command', {'id':saved['id']})['result']['command'].endswith("'localhost'")
    assert rpc('ssh.environment')['result']['os']=='linux'
    assert rpc('ui.info', id=19)['result']['protocol']=='dockyard-ui/1'
    asset=rpc('ui.read', {'path':'index.html'})['result']
    html=base64.b64decode(asset['content_base64']).decode()
    assert 'type="module"' not in html and 'crossorigin' not in html
    assert 'dockyard-bridge.js' in html and asset['size']==len(base64.b64decode(asset['content_base64']))
    assert b'event.source !== window.parent' in base64.b64decode(rpc('ui.read',{'path':'dockyard-bridge.js'})['result']['content_base64'])
    for path in ['../plugin.json','/etc/passwd','assets//x','%2e%2e/x','missing.js']:
        assert rpc('ui.read', {'path':path})['error']['code']==-32004
    assert rpc('unknown')['error']['code']==-32601
    p.stdin.write('{bad\n');p.stdin.flush();assert json.loads(p.stdout.readline())['error']['code']==-32700
    # Real PTY session through the same RPC used by xterm.js; no remote server.
    assert rpc('ssh.session.start', {'id':'missing','cols':80,'rows':24})['error']['code']==-32602
    assert rpc('ssh.session.start', {'id':saved['id'],'cols':0,'rows':24})['error']['code']==-32602
    session=rpc('ssh.session.start', {'id':saved['id'],'cols':80,'rows':24})['result']['session']
    output=b''
    while b'READY' not in output:
        output+=base64.b64decode(rpc('ssh.session.read', {'session':session})['result']['data'])
    assert rpc('ssh.session.resize', {'session':session,'cols':100,'rows':30})['result']['ok']
    assert rpc('ssh.session.resize', {'session':session,'cols':0,'rows':30})['error']['code']==-32602
    assert rpc('ssh.session.write', {'session':session,'data':'not base64'})['error']['code']==-32602
    assert rpc('ssh.session.write', {'session':session,'data':base64.b64encode(b'x'*8193).decode()})['error']['code']==-32602
    assert rpc('ssh.session.write', {'session':session,'data':base64.b64encode('中文\n'.encode()).decode()})['result']['ok']
    output=b''
    while True:
        result=rpc('ssh.session.read', {'session':session})['result']
        output+=base64.b64decode(result['data'])
        if result['exited']:
            assert result['exitCode']==7, result
            break
    assert b'30 100' in output and 'ANSWER:中文'.encode() in output, output
    assert rpc('ssh.session.close', {'session':session})['result']['closed']
    assert rpc('ssh.session.close', {'session':session})['result']['closed']
    assert rpc('ssh.session.read', {'session':session})['error']['code']==-32602
    # Concurrent handler output must remain separate JSON lines and retain numeric IDs.
    for i in range(30):p.stdin.write(json.dumps({'jsonrpc':'2.0','id':i,'method':'ssh.list'})+'\n')
    p.stdin.flush();assert {json.loads(p.stdout.readline())['id'] for _ in range(30)}==set(range(30))
    p.stdin.close();assert p.wait(timeout=5)==0
    p=start();assert len([c for c in rpc('ssh.list')['result'] if c.get('kind') != 'wsl'])==1
    assert rpc('ssh.delete',{'id':saved['id']})['result']['deleted']
    assert not [c for c in rpc('ssh.list')['result'] if c.get('kind') != 'wsl']
    p.stdin.close();assert p.wait(timeout=5)==0
print('stdio / persistence / invalid parameters / concurrent IDs / UI resources / PTY sessions / EOF: PASS')
