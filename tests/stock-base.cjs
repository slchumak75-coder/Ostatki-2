const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const assert=require('node:assert/strict');

const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,calls=[];
w.scrollTo=()=>{};
w.setInterval=()=>1;
const items=[{
  excelRow:8,sku:'001',warehouse:'Склад Мир',group:'Кабели',name:'Кабель медный силовой 3х2,5',closingStock:0,
  supplier:'Поставщик',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
}];
const report={fileName:'Тест.xlsx',items,periods:[],params:{},warehouses:[],groups:[],suppliers:[],totalItems:1,overstockItemsCount:0};
const catalog=[
  {id:1,name:'Кабель медный силовой 3х2,5',vendorCode:'001',priceWholesale:10,warehouseAll:'0',available:false},
  {id:2,name:'Кабель медный силовой 3х2,5',vendorCode:'009',priceWholesale:13.4,warehouseAll:'3',available:true},
  {id:3,name:'Кабель медный силовой 3х2,5',vendorCode:'000',priceWholesale:9,warehouseAll:'0',available:false},
];
w.fetch=async(path,options={})=>{
  calls.push({path,options});
  if(path==='api/stock-base/catalog')return {ok:true,json:async()=>({items:catalog})};
  if(path==='api/stock-base/replace'){
    const request=JSON.parse(options.body);
    assert.deepEqual(request,{excelRow:8,catalogId:2});
    const updated={...report,items:report.items.map(item=>item.excelRow===8?{...item,name:catalog[1].name,sku:catalog[1].vendorCode,purchasePrice:catalog[1].priceWholesale}:item)};
    return {ok:true,json:async()=>({report:updated})};
  }
  if(path==='api/properties')return {ok:true,json:async()=>({properties:{},markStocks:{},nomenclature:{}})};
  if(path==='api/column-widths')return {ok:true,json:async()=>({widths:{}})};
  if(path==='api/state')return {ok:true,json:async()=>({report})};
  return {ok:true,json:async()=>({})};
};
const source=fs.readFileSync('internal/server/web/app.js','utf8').replace('  bootstrap();',`  window.__stockBase={state,toggleStockBaseMode,stockBaseArticleKey,stockBaseSuggestions};bootstrap();`);
w.eval(source);
const wait=()=>new Promise(resolve=>setTimeout(resolve,60));

(async()=>{
  try{
    await wait();
    const {state,toggleStockBaseMode}=w.__stockBase;
    const baseButton=d.getElementById('btnStockBaseMode');
    const otherButton=d.getElementById('btnStockSearchMode');
    assert.equal(baseButton.textContent,'База');
    assert.equal(baseButton.previousElementSibling,otherButton,'«База» sits immediately to the right of «Другой склад»');

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true);
    assert.ok(otherButton.disabled,'the warehouse hint mode is disabled while base mode is active');
    assert.ok(d.querySelector('.stock-mode-switch').classList.contains('stock-base-active'),'the warehouse hint mode is visually dimmed');
    const nameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    assert.ok(nameCell.classList.contains('stock-base-unavailable'),'unavailable nomenclature is highlighted');
    const input=nameCell.querySelector('[data-edit-name="8"]');
    input.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    const pop=d.getElementById('warehouseStockPopover');
    assert.ok(!pop.classList.contains('hidden'),'hover opens the base comparison suggestions');
    assert.match(pop.textContent,/Нет в наличии по базе/);
    const choices=[...pop.querySelectorAll('[data-stock-base-product]')];
    assert.deepEqual(choices.map(button=>Number(button.dataset.stockBaseProduct)),[2],'zero-stock catalog rows are never suggested');
    choices[0].click();
    await wait();
    assert.equal(calls.filter(call=>call.path==='api/stock-base/replace').length,1);
    assert.equal(state.rowMap.get(8).name,'Кабель медный силовой 3х2,5');
    assert.equal(state.rowMap.get(8).sku,'009');
    assert.equal(state.rowMap.get(8).purchasePrice,13.4);
    assert.ok(!d.querySelector('#tableBody [data-stock-row="8"]').classList.contains('stock-base-unavailable'),'matched in-stock replacement is no longer red');
    assert.ok(state.hasUnsavedChanges,'replacement marks the statement as modified');

    baseButton.click();
    assert.equal(state.stockBaseMode,false);
    assert.ok(!d.querySelector('.stock-mode-switch').classList.contains('stock-base-active'));
    console.log('Stock-base UI tests passed');
  }catch(error){
    console.error(error);
    process.exitCode=1;
  }finally{dom.window.close();}
})();
