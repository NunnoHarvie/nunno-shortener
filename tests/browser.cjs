const {chromium}=require(process.env.PLAYWRIGHT_CORE||'playwright-core');
const {spawn}=require('node:child_process'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto'),assert=require('node:assert/strict');
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'nunno-qa-'));
const base='http://127.0.0.1:18087',secret=()=>crypto.randomBytes(32).toString('hex'),password=secret();
const app=spawn(path.resolve(process.argv[2]),[],{cwd:dir,stdio:'inherit',env:{...process.env,APP_ENV:'development',APP_BASE_URL:base,ADMIN_HOST:'127.0.0.1:18087',APP_ALLOWED_HOSTS:'127.0.0.1:18087',APP_PORT:'18087',DATABASE_PATH:path.join(dir,'db.sqlite'),ADMIN_USERNAME:'tester',ADMIN_INITIAL_PASSWORD:password,ANALYTICS_HASH_SECRET:secret(),ENCRYPTION_KEY:secret(),SESSION_SECRET:secret(),BACKUP_ENABLED:'false',HEALTH_ENABLED:'false'}});
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,headless:true});
 try{
 const page=await browser.newPage({viewport:{width:1440,height:960}});page.setDefaultTimeout(5000);
 const errors=[];page.on('pageerror',err=>errors.push(String(err)));
 const shot=name=>page.screenshot({path:'test-results/'+name+'.png'});
 const goto=async p=>{let res=await page.goto(base+p);assert.equal(res.status(),200,p);assert.ok(!(await page.locator('body').innerText()).includes('Halaman tidak dapat dimuat'),p)};
 await goto('/login');await shot('login');await page.fill('[name=username]','tester');await page.fill('[name=password]',password);
 await page.click('button.primary');await page.waitForURL('**/admin');await shot('empty');
 await page.fill('[name=dest]','https://example.org/hello');await page.click('[value=quick]');await page.waitForURL('**/edit?*');
 const alias=await page.inputValue('[name=alias]');await page.fill('[name=title]','Katalog Desember');await page.click('[value=save]');await page.waitForLoadState('networkidle');
 assert.equal(await page.inputValue('[name=title]'),'Katalog Desember');
 const r=await page.request.get(base+'/'+alias+'?utm_source=newsletter',{maxRedirects:0});assert.equal(r.status(),302);
 await page.waitForTimeout(700);
 if(process.env.JSQR){
 const decode=require(process.env.JSQR);
 await goto('/admin/qr?id=1');
 for(const format of ['png','svg']){
 const pixels=await page.evaluate(async format=>{
 const img=new Image();img.src='?image=1&id=1&size=260&format='+format;await img.decode();
 const canvas=document.createElement('canvas');canvas.width=canvas.height=260;const ctx=canvas.getContext('2d');ctx.drawImage(img,0,0,260,260);
 return Array.from(ctx.getImageData(0,0,260,260).data)
 },format);
 assert.equal(decode(Uint8ClampedArray.from(pixels),260,260)?.data,base+'/'+alias);
 console.log(format+' decoded correctly');
 }
 }
 for(const width of [1440,390]){
 await page.setViewportSize({width,height:width===390?844:960});
 for(const tab of ['','links','analytics','live','qr?id=1','tools','bio','monitor','integrations','system','backups','audit','security','settings','edit?id=1']){
 await goto('/admin'+(tab?'/'+tab:''));await page.waitForTimeout(80);
 if(!tab||['links','analytics','edit?id=1'].includes(tab))await shot((tab.split('?')[0]||'home')+width);
 if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1))errors.push('overflow '+tab+' '+width);
 if(!tab){assert.equal(await page.locator('.numbers strong').nth(2).textContent(),'1');if(width<500){await page.click('[data-menu]');assert.ok(await page.locator('aside').isVisible());await page.keyboard.press('Escape')}}
 }
 }
 await goto('/admin/edit?id=1');
 await page.getByText('Aturan pintar & pengujian A/B').click();
 await page.getByRole('button',{name:'＋ Aturan'}).click();
 const rule=page.locator('.builder .rule').first();
 await rule.getByLabel('Nama').fill('Mobile');
 await rule.getByLabel('Tujuan').fill('https://example.com/android');
 await rule.getByLabel('Nilai').fill('Android');
 await page.click('[value=save]');await page.waitForLoadState('networkidle');
 assert.match(await page.inputValue('[name=rules]'),/Android/);
 await goto('/admin/security');await page.locator('input[name=current]').first().fill(password);await page.click('[value=setup]');
 assert.ok(await page.locator('img[alt="QR autentikator"]').evaluate(img=>img.naturalWidth>0));
 await goto('/admin/bio');await page.fill('[name=alias]','bio-test');await page.fill('[name=name]','Nama profil');await page.fill('[name=lines]','Katalog | /'+alias);await page.check('[name=published]');await page.click('[value=bio]');await goto('/bio/bio-test');
 assert.equal(await page.locator('a.primary').count(),1);
 await goto('/admin/integrations');await page.fill('[name=name]','local');await page.check('input[value=read]');await page.click('button[value=key]');
 const key=await page.locator('.notice pre').innerText();assert.equal((await page.request.get(base+'/api/v1/links',{headers:{Authorization:'Bearer '+key}})).status(),200);
 await goto('/admin');await page.click('[data-theme]');await shot('dark');
 assert.deepEqual(errors,[]);console.log('Browser QA OK',dir);
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>app.kill());

