// NODE_PATH=/tmp/ui-check/node_modules node tests/column-widths-migration.cjs
const {JSDOM}=require('jsdom');
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync('internal/server/web/index.html','utf8'),js=fs.readFileSync('internal/server/web/app.js','utf8');
const tick=()=>new Promise(r=>setTimeout(r,60));
async function run(widths){
 const dom=new JSDOM(html,{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
 const w=dom.window,d=w.document,calls=[];
 w.ResizeObserver=class{observe(){}};
 w.scrollTo=()=>{};w.setInterval=()=>1;
 w.fetch=async(path,options={})=>{
  if(options&&options.body)calls.push({path,body:JSON.parse(options.body)});
  if(path==='api/column-widths')return {ok:true,json:async()=>({widths})};
  if(path==='api/properties')return {ok:true,json:async()=>({properties:{}})};
  return {ok:true,json:async()=>({report:{items:[{excelRow:8,sku:'001',name:'Товар',warehouse:'Склад',group:'Группа',closingStock:5,sumSalesLast12M:3,salesSegment:2,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:1}],params:{},warehouses:[],suppliers:[],groups:[],periods:[],fileName:'1C.xlsx'}})};
 };
 w.eval(js);
 try{
  await tick();
  const count=d.querySelectorAll('#itemsTable thead th').length;
  assert.equal(count,15,'The statement table no longer includes the Journal column');
  assert.equal(d.querySelectorAll('#itemsTable > colgroup > col').length,count,'Column widths match the current table');
  const savedCall=calls.filter(c=>c.path==='api/column-widths'&&c.body.widths&&Array.isArray(c.body.widths.itemsTable)).at(-1);
  assert.ok(savedCall,'Migrated widths persist to the server');
  assert.equal(savedCall.body.widths.itemsTable.length,count);
  assert.equal(Object.hasOwn(savedCall.body.widths,'__journalColumn'),false,'The obsolete Journal marker is removed');
  assert.deepEqual(savedCall.body.widths.itemsTable,[60,140,90,120,80,260,50,60,70,80,90,70,60,80,120],
   'The old Journal width is discarded and the plus column moves to the front');
  await tick();
  assert.equal(calls.filter(c=>c.path==='api/column-widths'&&Array.isArray(c.body?.widths?.itemsTable)).length,1,'Migration is persisted once');
 }finally{w.close();}
}
(async()=>{
 const legacy=[140,90,120,80,260,50,60,32,60,70,80,90,70,60,80,120];
 await run({itemsTable:legacy,__journalColumn:true,suppliersTable:[100,200]});
 console.log('Legacy widths migrate without the removed Journal column');
})().catch(e=>{console.error(e);process.exitCode=1;});
