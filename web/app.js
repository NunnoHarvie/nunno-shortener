'use strict';
const $ = s=>document.querySelector(s);
const all = s=>[...document.querySelectorAll(s)];
if(!document.body.classList.contains('bio'))document.body.classList.toggle('dark',localStorage.theme==='dark'||(!localStorage.theme&&matchMedia('(prefers-color-scheme: dark)').matches));
$('[data-theme]')?.addEventListener('click',()=>{localStorage.theme=document.body.classList.toggle('dark')?'dark':'light'});
document.addEventListener('click',e=>{
 const menu=$('aside');
 if(e.target.closest('[data-menu]'))menu.classList.toggle('open');
 else if(!e.target.closest('aside'))menu?.classList.remove('open');
});
document.addEventListener('keydown',e=>{if(e.key==='Escape')$('aside')?.classList.remove('open')});
$('[data-back]')?.addEventListener('click',()=>history.back());
$('[data-eye]')?.addEventListener('click',()=>{const p=$('.password input');p.type=p.type==='password'?'text':'password'});
$('[data-all]')?.addEventListener('change',e=>all('[name=ids]').forEach(c=>c.checked=e.target.checked));
all('select[data-value]').forEach(s=>{if([...s.options].some(o=>o.value===s.dataset.value))s.value=s.dataset.value});
all('[data-submit]').forEach(s=>s.onchange=()=>s.form.requestSubmit());
all('[data-confirm]').forEach(b=>b.onclick=()=>confirm(b.dataset.confirm));
all('form[method=post]').forEach(f=>f.addEventListener('submit',e=>{
 if(f.classList.contains('editor')&&['301','308'].includes(f.elements.redirect.value)&&!confirm('Browser dapat menyimpan redirect permanen. Lanjutkan?')){e.preventDefault();return}
 f.setAttribute('aria-busy','true');
 if(e.submitter)e.submitter.textContent='Memproses…';
}));
function toast(msg){const t=document.createElement('div');t.className='toast';t.role='status';t.textContent=msg;document.body.append(t);setTimeout(()=>t.remove(),2500)}
setTimeout(()=>$('.toast')?.remove(),2600);
async function copy(s){try{await navigator.clipboard.writeText(s);toast('Disalin')}catch{prompt('Salin URL',s)}}
all('[data-copy]').forEach(b=>b.onclick=()=>copy(b.dataset.copy));
const live=$('#live');
if(live)setInterval(async()=>{if(document.hidden)return;try{const r=await fetch(location.href);if(r.redirected)return location.reload();const page=new DOMParser().parseFromString(await r.text(),'text/html');const t=page.querySelector('#live tbody');if(t)live.querySelector('tbody').replaceWith(t)}catch{}},8000);
const qr=$('#qr');
if(qr)qr.onchange=()=>{const p=new URLSearchParams(new FormData(qr));p.delete('download');$('#qrimage').src='?'+p};
const utm=$('#utm');
if(utm){
 const build=()=>{try{const u=new URL(utm.elements.url.value);if(!['http:','https:'].includes(u.protocol))throw Error();for(const [k,v]of new FormData(utm))if(k.startsWith('utm_')&&v)u.searchParams.set(k,v);return $('output').textContent=u.href}catch{$('output').textContent='Masukkan URL HTTP atau HTTPS.'}};
 utm.oninput=build;
 $('[data-copy-output]').onclick=()=>{const s=build();if(s)copy(s)};
 $('[data-shorten]').onclick=()=>{const s=build();if(s){sessionStorage.campaign=s;location.href='/admin/edit'}};
 all('[data-preset]').forEach(b=>b.onclick=()=>{for(const [k,v]of new URLSearchParams(b.dataset.preset))if(k.startsWith('utm_'))utm.elements[k].value=v;build()});
}
if($('#dest')&&!$('#dest').value&&sessionStorage.campaign){$('#dest').value=sessionStorage.campaign;sessionStorage.removeItem('campaign')}
const editor=$('.editor');
if(editor)editor.oninput=()=>{const card=$('.preview');card.querySelector('b').textContent=editor.elements.previewtitle.value||editor.elements.title.value;card.querySelector('p').textContent=editor.elements.description.value;card.querySelector('small').textContent=editor.elements.domain.value};
