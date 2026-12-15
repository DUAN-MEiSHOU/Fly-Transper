import subprocess,os,tempfile,pathlib,sys,time,urllib.request
import cv2,numpy as np
from playwright.sync_api import sync_playwright
out=pathlib.Path('output/playwright')
out.mkdir(exist_ok=True,parents=True)
profile=tempfile.TemporaryDirectory()
def start_server():
 return subprocess.Popen([sys.argv[1] if len(sys.argv)>1 else 'Fly.exe','--test'],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,creationflags=subprocess.CREATE_NO_WINDOW,env=dict(os.environ,FLY_TEST_DIR=profile.name))
p=start_server()
try:
 url=p.stdout.readline().decode().strip()
 assert url.startswith('http'),url
 dirs=set(pathlib.Path(tempfile.gettempdir()).glob("FlyTransfer-*"))
 with sync_playwright() as pw:
  b=pw.chromium.launch(channel='chrome',args=['--no-proxy-server'])
  a=b.new_page(viewport={'width':1200,'height':800})
  a.set_default_timeout(6000)
  a.on('pageerror',lambda e:print('PC error',e))
  a.goto(url)
  a.locator("#qr[src]").wait_for();a.wait_for_timeout(300)
  img=a.locator('#qr').screenshot()
  link=cv2.QRCodeDetector().detectAndDecode(cv2.imdecode(np.frombuffer(img,np.uint8),0))[0]
  print('QR',link.split('#')[0],flush=True)
  assert link
  m=b.new_page(viewport={'width':390,'height':844},is_mobile=True,has_touch=True)
  m.set_default_timeout(7000)
  m.on('pageerror',lambda e:print('Mobile error',e))
  m.goto(link)
  m.locator('#input').wait_for()
  a.locator('#known').wait_for()
  if '--docs' in sys.argv:
   a.set_viewport_size({'width':1110,'height':830})
   m.fill('#input','周末去海边，路线和集合地点都放在行程单里了。')
   m.click('#send')
   a.get_by_text('周末去海边',exact=False).wait_for()
   a.set_input_files('#files',{'name':'海边两日游 · 行程单.pdf','mimeType':'application/pdf','buffer':bytes(384000)})
   m.locator('.file').filter(has_text='海边两日游').wait_for()
   a.wait_for_timeout(3300)
   assert not a.locator('#address').is_visible() and not a.locator('#qr').is_visible()
   a.screenshot(path='docs/desktop.png',full_page=True)
   m.emulate_media(color_scheme='dark')
   m.screenshot(path='docs/mobile.png',full_page=True)
   a.on('dialog',lambda d:d.accept())
   a.click('#quit')
   p.wait(timeout=5)
   b.close()
   sys.exit(0)
  guest=b.new_page()
  guest.goto(link)
  guest.get_by_text('电脑已绑定其他浏览器',exact=False).wait_for(timeout=4000)
  guest.close()
  with a.expect_response('**/shortcut?on') as result:
   a.locator('#hot').check()
  if result.value.status==409:
   print('Hotkey in use, checking fallback')
   a.get_by_text('无法设置，请检查连接或快捷键占用').wait_for()
  else:
   a.get_by_text('已开启 Ctrl + Alt + J').wait_for()
   a.locator('#hot').uncheck()
   a.get_by_text('快捷发送已关闭').wait_for()
  assert m.evaluate("fetch('/shortcut?on',{method:'POST',headers:{'X-Key':key}}).then(r=>r.status)")==403
  start=time.perf_counter()
  m.locator('#input').fill('你好，电脑！🌱\n换行 <b>test</b>')
  m.click('#send')
  a.locator('.content').wait_for()
  print('first delivery ms', int((time.perf_counter()-start)*1000))
  assert '🌱'  in a.locator('.content').inner_text()
  a.locator('#input').fill('回传成功')
  a.press('#input','Control+Enter')
  m.get_by_text('回传成功',exact=True).wait_for()
  for src,dst,name,data in [(m,a,'照片 +测试 🎈.bin',os.urandom(2**20+3)),(a,m,'empty.txt',b''),(a,m,'电脑文件.zip',os.urandom(65539))]:
   src.set_input_files('#files',{'name':name,'mimeType':'application/octet-stream','buffer':data})
   f=dst.locator('article').filter(has_text=name)
   f.wait_for()
   with dst.expect_download() as dl:f.locator('a').click()
   assert dl.value.suggested_filename==name,dl.value.suggested_filename
   assert dl.value.path().read_bytes()==data
   print('download OK',len(data),flush=True)
  m.evaluate("document.addEventListener('copy',e=>{window.copied=document.activeElement.value;e.preventDefault()})")
  m.locator('article').filter(has_text='回传成功').locator('button').click()
  assert m.evaluate("window.copied")=='回传成功'
  a.screenshot(path=out/'desktop.png',mask=[a.locator('#qr'),a.locator('#ip')])
  m.screenshot(path=out/'mobile.png')
  assert m.evaluate("fetch('/state',{method:'POST'}).then(r=>r.status)")==401
  assert m.evaluate("fetch('/quit',{method:'POST',headers:{'X-Key':key}}).then(r=>r.status)")==403
  for page in [a,m]:
   assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
  a.evaluate("Object.defineProperty(navigator.clipboard,'readText',{value:async()=> '测试剪贴板'})")
  a.click('#clip')
  m.get_by_text('测试剪贴板',exact=True).wait_for()
  a.on('dialog' ,lambda d:d.accept())
  a.locator('article .secondary').first.click()
  m.locator("article").nth(5).wait_for(state="detached")
  if '--idle' in sys.argv:
   polls=[]
   a.on('request',lambda req: polls.append(1) if '/state?' in req.url else None)
   a.wait_for_timeout(28000)
   print('idle state requests in 28s',len(polls))
   assert 1<=len(polls)<=2
   m.fill('#input','恢复后发送')
   m.click('#send')
   a.get_by_text('恢复后发送',exact=True).wait_for()
  a.click('#quit')
  p.wait(timeout=5)
  assert any(not d.exists() for d in dirs)
  p=start_server()
  url=p.stdout.readline().decode().strip()
  a.goto(url)
  a.locator('#known').wait_for()
  a.fill('#input','程序重启自动重连')
  a.click('#send')
  m.get_by_text('程序重启自动重连').wait_for(timeout=22000)
  assert m.locator('article').count()==1
  m.goto(link.split('#')[0])
  m.get_by_text('程序重启自动重连').wait_for()
  a.click('#forget')
  a.locator('#qr[src]').wait_for()
  m.locator('#off').wait_for()
  assert not pathlib.Path(profile.name,'test-pair.dat').exists()
  p_old=m.evaluate("fetch('/state',{method:'POST',headers:{'X-Key':key}}).then(r=>r.status)")
  assert p_old==401
  a.click('#quit')
  p.wait(timeout=5)
  print('PAIR + RESTART + REVOKE OK')
  print('PASS')
  b.close()
finally:
 if p.poll() is None:p.terminate()
