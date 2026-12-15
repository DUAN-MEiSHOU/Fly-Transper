
const $=id=>document.getElementById(id), box=$('input')
const desktop=location.hostname==='127.0.0.1'
let invite=location.hash.slice(1), key='', pc=desktop, link, rev=-1, timer, stopped=false, sending=false
let boot='',paired=false, reauth=false
if(invite)history.replaceState(null,'','/')
if(desktop){
 key=invite||sessionStorage.fly
 if(key)sessionStorage.fly=key
}
function clearRoom(){
 rev=-1
 $('feed').replaceChildren()
 $('layout').hidden=true
 $('count').textContent='0'
 $('empty').hidden=false
}
async function connect(signal){
 const res=await fetch('/challenge',{method:'POST',signal})
 if(!res.ok)throw Error()
 const info=await res.json()
 if(signal.aborted)return
 let root
 try{root=localStorage.getItem('fly.device')}catch{stop('请允许 Safari 保存网站数据后重新扫码。');return}
 if(!info.paired){
 if(!/^[a-f0-9]{32}$/.test(invite)){stop('请扫描电脑上的新配对码。');return}
 const id=Array.from(crypto.getRandomValues(new Uint8Array(16)),v=>v.toString(16).padStart(2,'0')).join('')
 root=sha256.hmac(invite,'device:'+id)
 try{localStorage.setItem('fly.device',root)}catch{stop('无法保存配对，请允许网站存储并重新扫码。');return}
 const proof=sha256.hmac(root,'session:'+info.boot)
 const result=await fetch('/pair',{method:'POST',signal,headers:{'X-Key':proof,'X-Device':id}})
 if(!result.ok){stop(result.status===507?'电脑无法保存配对，请检查磁盘权限。':'配对码已失效，请重新扫码。');return}
 }else if(!root){stop('电脑已绑定其他浏览器，请在电脑上解除配对后重新扫码。');return}
 if(signal.aborted)return
 invite=''
 if(boot!==info.boot)clearRoom()
 boot=info.boot
 key=sha256.hmac(root,'session:'+boot)
}
function toast(t){$('toast').textContent=t;$('toast').hidden=false;clearTimeout(timer);timer=setTimeout(()=>$('toast').hidden=true,3000)}
function stop(t){stopped=true;$('layout').hidden=$('quit').hidden=$('status').hidden=true;$('off').hidden=false;$('off').textContent=t;$('feed').replaceChildren();box.value='';if(desktop)sessionStorage.removeItem('fly')}
function request(path,signal){return fetch('/'+path,{method:'POST',signal,headers:{'X-Key':key}})}
function size(n){let i=0;while(n>=1024&&i<3){n/=1024;i++}return Number(n.toFixed(2))+' '+['B','KB','MB','GB'][i]}
function el(parent,tag,cls,t,icon){
 const e=document.createElement(tag);e.className=cls
 if(icon)e.innerHTML='<svg aria-hidden="true"><use href="#'+icon+'"/></svg>'
 if(t)e.append(document.createTextNode(t));parent.append(e);return e
}
async function copy(t,node){
 try{if(!navigator.clipboard)throw Error();await navigator.clipboard.writeText(t)}
 catch{
 const a=el(document.body,'textarea','');a.value=t;a.style='position:fixed;top:0;opacity:0';a.readOnly=true;a.focus();a.select();a.setSelectionRange(0,t.length)
 let ok=false;try{ok=document.execCommand('copy')}catch{}a.remove()
 if(!ok){if(node){const r=document.createRange();r.selectNodeContents(node);getSelection().removeAllRanges();getSelection().addRange(r);toast('请长按选中的文字复制')}else prompt('请复制链接',t);return}
 }
 toast('已复制')
}
function render(items,ids){
 const feed=$('feed')
 const live=new Set(ids)
 for(const c of Array.from(feed.children))if(!live.has(c.dataset.id))c.remove()
 const fragment=document.createDocumentFragment()
 if(rev>=0&&items.length){
 const incoming=items.filter(x=>x.PC!==pc)
 if(incoming.length){
 if(document.hidden)document.title='收到新内容 · 轻传'
 toast(incoming[0].Name?'收到文件 · '+incoming[0].Name:'收到新文字')
 }
 }
 $('count').textContent=ids.length;$('empty').hidden=ids.length>0

 for(const x of items){
 const card=el(fragment,'article',''),meta=el(card,'div','meta',x.PC?'电脑':'手机',x.PC?'pc':'phone')
 card.dataset.id=x.ID
 el(meta,'span','',new Date(x.Time).toLocaleTimeString('zh-CN',{hour:'2-digit',minute:'2-digit'}))
 if(pc)el(meta,'button','secondary','移除').onclick=async()=>{
 if(!confirm('从两端移除本条记录和临时副本？'))return
 try{if(!(await request('delete?'+x.ID)).ok)throw Error()}catch{toast('移除失败，请稍后重试')}
 }
 const row=el(card,'div','row')
 if(x.Name){
 const f=el(row,'div','file','','paper'),d=el(f,'div','',x.Name);el(d,'small','',size(x.Size))
 const a=el(row,'a','','下载','down');a.href='/get/'+x.ID;a.download=x.Name
 }else{
 const txt=el(row,'div','content',x.Text)
 el(row,'button','','复制','copy').onclick=()=>copy(x.Text,txt)
 }
 }
 feed.prepend(fragment)
}
let ctrl, online=false, hot=false, failed=0, retry=900, next
function refresh(){
 clearTimeout(next)
 if(ctrl)ctrl.abort()
 sync(false)
}
async function sync(wait){
 if(stopped)return
 const mine=ctrl=new AbortController()
 const timeout=setTimeout(()=>mine.abort(),wait?34000:8000)
 let delay=0
 try{
 if(!desktop&&!key)await connect(mine.signal)
 if(stopped||ctrl!==mine)return
 const query=new URLSearchParams({rev,online,hot,failed,boot,paired,wait:wait?'1':'0'})
 const r=await request('state?'+query,mine.signal)
 if(ctrl!==mine)return
 if(r.status===410&&!desktop){clearRoom();key='';throw Error()}
 if(r.status===401){
 if(!desktop&&!reauth){reauth=true;key='';clearRoom();return}
 stop('配对已失效，请在电脑上查看配对状态。');return
 }
 reauth=false
 const data=await r.json()
 if(stopped||ctrl!==mine)return
 retry=900
 pc=data.pc
 online=data.online
 $('clip').hidden=!pc||!navigator.clipboard?.readText
 if(pc){
 boot=data.boot;paired=data.paired;hot=data.hot
 if($('hot'))$('hot').checked=hot
 if(rev>=0&&data.failed>failed)toast('快捷发送失败，请检查剪贴板文字和剩余容量')
 failed=data.failed
 }
 $('layout').hidden=false;$('quit').hidden=$('side').hidden=!pc;$('app').classList.toggle('mobile',!pc)
 $('heading').textContent=pc?'发送到手机':'发送到电脑';$('help').hidden=!pc
 $('status').textContent=pc?(data.online?'手机已连接':'等待手机连接'):(data.online?'电脑已连接':'电脑页面未响应')
 $('status').classList.toggle('online',data.online)
 $('usage').textContent=size(data.used)+' / 2 GB'
 if(data.items){render(data.items,data.ids);rev=data.rev}
 $('tip').hidden=pc
 if(pc){
 $('known').hidden=!paired
 $('invite').hidden=paired
 $('address').textContent=data.address
 $('forget').textContent=paired?'解除配对':'更换配对码'
 if(link!==data.link){
 if(link)URL.revokeObjectURL($('qr').src)
 link=null
 $('qr').removeAttribute('src')
 if(data.link){
 const qr=await request('qr',mine.signal);if(!qr.ok)throw Error()
 const blob=await qr.blob()
 if(ctrl!==mine)return
 $('qr').src=URL.createObjectURL(blob);link=data.link;$('ip').textContent=new URL(link).host
 }else link=undefined
 }
 }
 }catch{ if(ctrl!==mine||stopped)return;if(!desktop){key='';reauth=false}delay=retry;retry=Math.min(15000,retry*2); $('status').classList.remove('online');$('status').textContent='已断开，正在重连';if(rev<0){$('off').hidden=false;$('off').textContent='请确认电脑上的轻传仍在运行，或重新扫码。'}}
 finally{
 clearTimeout(timeout)
 if(ctrl===mine&&!stopped){
 ctrl=null
 if(rev>=0)$('off').hidden=true
 if(delay)next=setTimeout(()=>sync(false),delay)
 else sync(true)
 }
 }
}
function upload(data,name){
 return new Promise((resolve,reject)=>{
 const req=new XMLHttpRequest()
 req.open('POST',name?'/file':'/text');req.setRequestHeader('X-Key',key)
 if(name)req.setRequestHeader('X-Name',encodeURIComponent(name))
 req.upload.onprogress=e=>{if(e.lengthComputable)$('bar').value=100*e.loaded/e.total}
 req.onload=()=>req.status===204?resolve():reject(req.status===413?'超出容量或条数限制，请在电脑移除旧记录':'发送失败，请检查连接')
 req.onerror=()=>reject('网络中断，请重新发送');req.send(data)
 })
}
async function send(files){
 if(sending)return toast('请等待当前传输完成')
 const text=box.value
 if(!files){
 if(!text.trim())return toast('请先输入文字')
 if(new Blob([text]).size>65536)return toast('文字超过 64 KB，请改发文件')
 }
 sending=$('pick').disabled=$('send').disabled=true
 try{
 if(files){
 $('progress').hidden=false
 for(let i=0;i<files.length;i++){
 const f=files[i];$('task').textContent=(i+1)+' / '+files.length+' · '+f.name;$('bar').value=0
 await upload(f,f.name)
 }
 }else{await upload(text);if(box.value===text)box.value=''}
 toast('已发送')
 }catch(e){toast(String(e))}
 finally{sending=$('pick').disabled=$('send').disabled=false;$('progress').hidden=true}
}
$('hot').onchange=async e=>{
 const cb=e.target
 cb.disabled=true
 try{
 const r=await request('shortcut?'+(cb.checked?'on':'off'))
 if(!r.ok)throw Error()
 toast(cb.checked?'已开启 Ctrl + Alt + J':'快捷发送已关闭')
 }catch{cb.checked=hot;toast('无法设置，请检查连接或快捷键占用')}
 finally{cb.disabled=false;refresh()}
}
$('clip').onclick=async()=>{
 if(sending)return
 try{
 const text=await navigator.clipboard.readText()
 if(!text.trim())return toast('剪贴板没有文字')
 if(new Blob([text]).size>65536)return toast('文字超过 64 KB，请改发文件')
 await upload(text);toast('剪贴板文字已发送')
 }catch(e){toast(typeof e==='string'?e:'无法读取剪贴板，请用 Ctrl + V 粘贴')}
}
$('pick').onclick=()=>$('files').click()
$('files').onchange=e=>{const a=Array.from(e.target.files);if(a.length)send(a);e.target.value=''}
$('send').onclick=()=>send()
box.onkeydown=e=>{if(e.ctrlKey&&e.key==='Enter')send()}
document.onpaste=e=>{if(e.clipboardData.files.length){e.preventDefault();send(Array.from(e.clipboardData.files))}}
document.ondragover=e=>{e.preventDefault();$('drop').classList.add('drag')}
document.ondragleave=e=>{if(!e.relatedTarget)$('drop').classList.remove('drag')}
document.ondrop=e=>{e.preventDefault();$('drop').classList.remove('drag');if(e.dataTransfer.files.length)send(Array.from(e.dataTransfer.files))}
$('share').onclick=()=>link&&copy(link)
$('quit').onclick=async()=>{
 if(!confirm('退出轻传将清空临时记录并中断传输。确定退出？'))return
 try{await request('quit')}catch{toast('连接已断开')}
 stop('轻传已断开，可以关闭这个页面。')
}
$('forget').onclick=async()=>{
 if(!confirm(paired?'解除配对会清空两端的传输记录和临时副本，未完成的上传将作废。已下载的文件不受影响。确定继续？':'更换后旧配对码将失效，确定继续？'))return
 try{const r=await request('forget');if(!r.ok)throw Error();refresh()}catch{toast('操作失败，请检查配对文件权限')}
}
if(desktop&&!key)stop('请双击电脑上的轻传程序。')
else{
 refresh()
 document.addEventListener('visibilitychange',()=>{if(!document.hidden){document.title='轻传 · Fly';refresh()}})
 window.addEventListener('online',refresh)
 window.addEventListener('pagehide',()=>{
 if(pc&&hot&&!stopped)fetch('/shortcut?off',{method:'POST',headers:{'X-Key':key},keepalive:true}).catch(()=>{})
 })
 window.addEventListener('pageshow',e=>{if(e.persisted)refresh()})
}
