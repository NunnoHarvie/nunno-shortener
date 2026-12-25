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
all('[data-copy]').forEach(b=>b.onclick=()=>copy(b.dataset.alias?new URL(b.dataset.copy).protocol+'//'+$('#copy-domain').value+'/'+b.dataset.alias:b.dataset.copy));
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
// Keep plain JSON as a no-script fallback. The editor serializes every input change.
function builder(area,variant){
 const model=JSON.parse(area.value||'[]')||[],root=document.createElement('div');
 const raw=area.closest('label');raw.before(root);raw.hidden=true;root.className='builder stack';
 const node=(parent,tag,text='',cls='')=>{const el=document.createElement(tag);el.textContent=text;el.className=cls;parent.append(el);return el};
 const sync=()=>area.value=JSON.stringify(model);
 const btn=(parent,label,fn)=>{const b=node(parent,'button',label);b.type='button';b.onclick=()=>{fn();draw();sync()};return b};
 const field=(parent,obj,key,name,type='text',options=[])=>{
 const wrap=node(parent,'label',name);
 const input=node(wrap,options.length?'select':'input');
 options.forEach(opt=>node(input,'option',opt));
 if(!options.length)input.type=type;
 if(type==='checkbox')input.checked=!!obj[key];else{input.value=obj[key]??'';input.required=true}
 if(type==='number'){input.min=1;input.max=100}
 if(key==='Field')input.setAttribute('list','fields');
 input.oninput=()=>{obj[key]=type==='checkbox'?input.checked:type==='number'?Number(input.value):input.value;sync()};
 };
 const draw=()=>{
 root.replaceChildren();
 node(root,'h2',variant?'Varian A/B · bobot aktif 100%':'Aturan redirect');
 model.forEach((item,i)=>{
 const box=node(root,'div','','stack rule');
 const head=node(box,'div','','row');node(head,'b','#'+(i+1));
 if(i)btn(head,'↑ Naik',()=>model.splice(i-1,0,model.splice(i,1)[0]));
 if(i+1<model.length)btn(head,'↓ Turun',()=>model.splice(i+1,0,model.splice(i,1)[0]));
 btn(head,'Hapus',()=>model.splice(i,1));field(head,item,'Disabled','Nonaktif','checkbox');
 const group=node(box,'div','','grid');
 field(group,item,'Name','Nama');field(group,item,'URL','Tujuan','url');
 if(variant)field(group,item,'Weight','Bobot (%)','number');
 else{
 field(group,item,'Op','Operator','text',['AND','OR']);
 item.Conditions.forEach((condition,j)=>{
 const line=node(box,'div','','row');
 field(line,condition,'Field','Sinyal');field(line,condition,'Value','Nilai');
 if(item.Conditions.length>1)btn(line,'Hapus kondisi',()=>item.Conditions.splice(j,1))
 });
 btn(box,'＋ Kondisi',()=>item.Conditions.push({Field:'device',Value:''}));
 }
 });
 btn(root,variant?'＋ Varian':'＋ Aturan',()=>model.push(variant?{Name:'',URL:'',Weight:50}:{Name:'',URL:'',Op:'AND',Conditions:[{Field:'os',Value:''}]}));
 };
 draw();
}
if(editor){
 const options=document.createElement('datalist');options.id='fields';
 'os country region device browser language app source domain day time date query.nama utm_source utm_medium utm_campaign utm_content utm_term utm_id'.split(' ').forEach(s=>options.append(new Option(s)));
 editor.append(options);
 builder(editor.elements.rules,false);builder(editor.elements.variants,true);
}
