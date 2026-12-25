'use strict';
// Local SVG plots. Only DOM text nodes receive labels.
function svg(parent,tag,attrs={},text=''){
 const n=document.createElementNS('http://www.w3.org/2000/svg',tag);
 for(const[k,v]of Object.entries(attrs))n.setAttribute(k,v);
 if(text)n.textContent=text;parent.append(n);return n
}
function chart(el){
 const data=JSON.parse(el.dataset.chart);if(!data.length)return;
 const w=el.clientWidth,h=202,pad=36,dx=(w-54)/Math.max(1,data.length-1);
 const x=i=>data.length===1?w/2:pad+i*dx;
 const peak=Math.max(4,Math.ceil(Math.max(...data.map(r=>+r.n))/4)*4);
 const y=n=>172-160*n/peak;
 el.replaceChildren();const g=svg(el,'svg',{viewBox:'0 0 '+w+' '+h});
 for(let i=0;i<=4;i++){let v=i*peak/4;svg(g,'line',{x1:pad,x2:w-10,y1:y(v),y2:y(v),stroke:'var(--line)'});svg(g,'text',{x:0,y:y(v)+4},String(v))}
 const tip=document.createElement('span');tip.className='tip';tip.hidden=true;el.append(tip);
 for(const [key,c]of [['n','var(--link)'],['u','#99a2be']]){
 const points=data.map((r,i)=>x(i)+','+y(+r[key])).join(' ');
 if(key==='n')svg(g,'polygon',{points:x(0)+',172 '+points+' '+x(data.length-1)+',172',fill:c,opacity:'.06'});
 svg(g,'polyline',{points,fill:'none',stroke:c,'stroke-width':2.4,'stroke-dasharray':key==='u'?'4 4':'','stroke-linejoin':'round'});
 if(data.length<48)data.forEach((r,i)=>svg(g,'circle',{cx:x(i),cy:y(+r[key]),r:key==='n'?4:2.5,fill:c}));
 }
 data.forEach((r,i)=>{
 if(i%Math.max(1,Math.ceil(data.length/(w/72)))===0)svg(g,'text',{x:x(i),y:196,'text-anchor':'middle'},r.label.slice(-5));
 const area=svg(g,'rect',{x:x(i)-dx/2,width:dx,height:174,fill:'transparent'});
 const msg=r.label+' · '+r.n+' klik · '+r.u+' unik';svg(area,'title',{},msg);
 area.onpointerenter=()=>{tip.textContent=msg;tip.hidden=false};area.onpointerleave=()=>tip.hidden=true;
 })
}
document.querySelectorAll('[data-chart]').forEach(el=>new ResizeObserver(()=>chart(el)).observe(el));
const world=document.querySelector('[data-world]');
if(world)fetch('/assets/world.json').then(r=>r.json()).then(items=>{
 const counts=Object.fromEntries(JSON.parse(world.dataset.world).map(r=>[r.label,+r.n]));
 const g=svg(world,'svg',{viewBox:'0 0 720 360'}),label=document.createElement('small');world.append(label);
 for(const [code,name,d]of items){
 const n=counts[code]||0,p=svg(g,'path',{d,fill:n?'var(--link)':'var(--line)',stroke:'var(--card)','stroke-width':.7,tabindex:n?0:-1});
 const msg=name+' · '+n+' klik';svg(p,'title',{},msg);
 p.onpointerenter=p.onfocus=p.onclick=()=>label.textContent=msg
 }
});
const heat=document.querySelector('[data-heat]');
if(heat){
 const counts=Object.fromEntries(JSON.parse(heat.dataset.heat).map(r=>[r.label,+r.n])),peak=Math.max(1,...Object.values(counts));
 ['Min','Sen','Sel','Rab','Kam','Jum','Sab'].forEach((d,i)=>{
 heat.append(document.createTextNode(d));for(let h=0;h<24;h++){let n=counts[i+'-'+String(h).padStart(2,'0')]||0;const el=document.createElement('span');el.title=d+' '+h+'.00 · '+n+' klik';el.style.opacity=.08+.92*n/peak;heat.append(el)}
 })
}
