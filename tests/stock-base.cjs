const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const assert=require('node:assert/strict');

const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,calls=[];
w.scrollTo=()=>{};
w.setInterval=()=>1;
const items=[
  {
    excelRow:8,sku:'001',barcode:'0460001234567',warehouse:'Склад Мир',group:'Кабели',name:'Кабель медный силовой 3х2,5',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:9,sku:'OTHER-1',barcode:'0460007654321',warehouse:'Склад Мир',group:'Кабели',name:'Кабель другой компании',closingStock:0,
    supplier:'ООО Другой поставщик',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:10,sku:'MISSING-PIPE',barcode:'0460009990001',warehouse:'Склад Мир',group:'Трубы',name:'Труба медная гофрированная 20 мм',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:11,sku:'NO-MATCH',barcode:'0460001111111',warehouse:'Склад Мир',group:'Ключи',name:'Совсем другое название без текстового совпадения',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:12,sku:'STOCKED',barcode:'0460008888888',warehouse:'Склад Мир',group:'Кабели',name:'Товар с ненулевым остатком',closingStock:3,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:13,sku:'IN-BASE',barcode:'0460007654321',warehouse:'Склад Мир',group:'Кабели',name:'Товар с наличием в базе',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:14,sku:'UNHIGHLIGHTED',barcode:'0460000000014',warehouse:'Склад Мир',group:'Кабели',name:'Не выделено подсветкой заказа',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:15,sku:'NO-BARCODE',barcode:'',warehouse:'Склад Мир',group:'Ключи',name:'Строка без штрихкода',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
];
const report={fileName:'Тест.xlsx',items,periods:[],params:{},warehouses:[],groups:[],suppliers:[],totalItems:items.length,overstockItemsCount:0};
let activeCatalogFileName='previous-base.xlsx';
const catalog=[
  {id:1,name:'Кабель медный силовой 3х2,5',vendorCode:'001',barcode:'0460001234567',priceWholesale:10,warehouseAll:'0',available:false},
  {id:2,name:'Кабель медный силовой 3x2.5',vendorCode:'000-ALT',barcode:'0460007654321',priceWholesale:13.4,warehouseAll:'3',available:true},
  {id:3,name:'Кабель медный силовой 3х2,5',vendorCode:'000',barcode:'0460001234567',priceWholesale:9,warehouseAll:'0',available:false},
  {id:4,name:'Труба медная 20 мм',vendorCode:'ALT-PIPE',barcode:'0460000000004',priceWholesale:22,warehouseAll:'3',available:true},
  {id:5,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-02',barcode:'0460000000005',priceWholesale:13,warehouseAll:'3',available:true},
  {id:6,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-03',barcode:'0460000000006',priceWholesale:14,warehouseAll:'3',available:true},
  {id:7,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-04',barcode:'0460000000007',priceWholesale:15,warehouseAll:'3',available:true},
  {id:8,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-05',barcode:'0460000000008',priceWholesale:16,warehouseAll:'3',available:true},
  {id:9,name:'Кабель медный силовой 3х2,5',vendorCode:'ALT-06',barcode:'0460000000009',priceWholesale:17,warehouseAll:'3',available:true},
];
w.fetch=async(path,options={})=>{
  calls.push({path,options});
  if(path==='api/stock-base/status')return {ok:true,json:async()=>({loaded:true,fileName:activeCatalogFileName})};
  if(path==='api/stock-base/catalog')return {ok:true,json:async()=>({items:catalog,fileName:activeCatalogFileName})};
  if(path==='api/stock-base/upload'){
    assert.equal(options.method,'POST');
    assert.ok(options.body instanceof w.FormData,'base upload uses browser multipart form data');
    activeCatalogFileName=options.body.get('file').name;
    return {ok:true,json:async()=>({items:catalog.length,fileName:activeCatalogFileName})};
  }
  if(path==='api/stock-base/replace'){
    const request=JSON.parse(options.body);
    assert.deepEqual(request,{excelRow:8,catalogId:2});
    const updated={...report,items:report.items.map(item=>item.excelRow===8?{...item,name:catalog[1].name,sku:catalog[1].vendorCode,barcode:catalog[1].barcode,purchasePrice:catalog[1].priceWholesale}:item)};
    return {ok:true,json:async()=>({report:updated})};
  }
  if(path==='api/params'){
    const params=JSON.parse(options.body);
    report.params=params;
    return {ok:true,json:async()=>({report:{...report,params}})};
  }
  if(path==='api/properties')return {ok:true,json:async()=>({properties:{},markStocks:{},nomenclature:{}})};
  if(path==='api/column-widths')return {ok:true,json:async()=>({widths:{}})};
  if(path==='api/state')return {ok:true,json:async()=>({report})};
  return {ok:true,json:async()=>({})};
};
const source=fs.readFileSync('internal/server/web/app.js','utf8').replace('  bootstrap();',`  window.__stockBase={state,toggleStockBaseMode,uploadStockBaseFile,prepareStockBaseCatalog,stockBaseSuggestions,reconcileStockBaseAgainstReport,refreshStockBasePresentation,syncStockSearchControls,collectParamsFromUI};bootstrap();`);
w.eval(source);
const wait=()=>new Promise(resolve=>setTimeout(resolve,60));

(async()=>{
  try{
    await wait();
    const {state,toggleStockBaseMode,prepareStockBaseCatalog,reconcileStockBaseAgainstReport,stockBaseSuggestions,refreshStockBasePresentation,syncStockSearchControls,collectParamsFromUI}=w.__stockBase;
    const waitForReconcile=async()=>{
      const deadline=Date.now()+3000;
      while(state.stockBaseReconciling){if(Date.now()>deadline)throw new Error('Timed out waiting for stock-base reconciliation');await new Promise(resolve=>setTimeout(resolve,10));}
    };
    const baseButton=d.getElementById('btnStockBaseMode');
    const otherButton=d.getElementById('btnStockSearchMode');
    const uploadButton=d.getElementById('btnUploadStockBase');
    assert.equal(d.getElementById('inpStockBaseSuggestionCount').value,'5','the best-analogs setting defaults to five');
    assert.equal(state.stockBaseSuggestionCount,5);
    assert.equal(collectParamsFromUI().stockBaseSuggestionCount,5,'the default count is included in calculation parameters');
    assert.equal(baseButton.textContent,'База');
    assert.equal(baseButton.previousElementSibling.classList.contains('stock-search-mode-wrap'),true,'the hint button and close control stay grouped together');
    assert.equal(baseButton.previousElementSibling.firstElementChild,otherButton,'«База» sits to the right of the «Другой склад» group');
    assert.equal(uploadButton.parentElement,d.getElementById('loadMenu'),'the base-upload control lives in the Load dropdown');
    assert.equal(uploadButton.textContent,'Загрузить базу','the upload action keeps its label after a base is saved');
    assert.match(uploadButton.title,/previous-base\.xlsx/,'the loaded base filename is available in the button tooltip');
    const baseStatus=d.getElementById('stockBaseStatus');
    assert.equal(baseStatus.previousElementSibling.id,'safetyStatus','the separate base status follows the saved-reference status');
    assert.equal(baseStatus.textContent,'База сохранена');
    assert.ok(baseStatus.classList.contains('stock-base-status-saved'));
    assert.equal(uploadButton.classList.contains('stock-base-loaded'),false,'the upload button no longer carries the loaded state');
    state.stockBaseUploading=true;syncStockSearchControls();
    assert.equal(uploadButton.textContent,'Загрузить базу','the upload label remains constant while the file is transferring');
    assert.equal(baseStatus.textContent,'Загрузка базы…','transfer progress is shown in the separate header status');
    state.stockBaseUploading=false;syncStockSearchControls();
    assert.equal(baseStatus.textContent,'База сохранена');
    const modeControls=d.querySelector('.stock-mode-controls');
    assert.ok(modeControls,'warehouse mode controls remain a shared semantic group');
    assert.equal(d.querySelector('.stock-mode-switch'),null,'the old joined mode switch is removed');
    assert.equal(d.getElementById('stockBaseFileInput').accept.includes('.xlsx'),true);
    const css=fs.readFileSync('internal/server/web/styles.css','utf8');
    assert.match(css,/\.tabs-bar-left\s*\{[^}]*flex-wrap:\s*wrap/s,'toolbar controls wrap instead of overlapping at narrow widths');
    assert.match(css,/\.stock-mode-controls\s*\{[^}]*gap:\s*6px/s,'warehouse mode buttons are visually separated');

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true);
    assert.ok(otherButton.disabled,'the warehouse hint mode is disabled while base mode is active');
    assert.ok(state.stockBaseByBarcode.has('0460001234567'),'catalog barcodes are indexed exactly');
    assert.equal(state.stockBaseRecords[0].barcode,'0460001234567','catalog rows retain their barcode');
    state.highlightedOrderRows=new Set([8]);
    assert.equal(await reconcileStockBaseAgainstReport(),true,'the complete ТД Комплект assortment reconciles');
    assert.deepEqual([...state.stockBaseUnavailableRows].sort((a,b)=>a-b),[8,10,11,12,14],'all ТД Комплект rows with a barcode lacking available exact stock are marked, regardless of order highlight or stock level');
    refreshStockBasePresentation();
    assert.ok(!state.stockBaseUnavailableRows.has(9),'rows from other suppliers are never compared');
    assert.ok(state.stockBaseUnavailableRows.has(12),'rows with nonzero statement stock are also compared');
    assert.ok(!state.stockBaseUnavailableRows.has(13),'an exact barcode available in the base is accepted');
    assert.ok(state.stockBaseUnavailableRows.has(14),'unhighlighted ТД Комплект rows are included');
    assert.ok(d.querySelector('#tableBody [data-stock-row="12"]').classList.contains('stock-base-unavailable'),'a nonzero-stock row is visibly included in the comparison');
    assert.ok(d.querySelector('#tableBody [data-stock-row="14"]').classList.contains('stock-base-unavailable'),'an unhighlighted row is visibly included in the comparison');
    assert.ok(!state.stockBaseUnavailableRows.has(15),'rows without a barcode cannot be compared exactly and are not guessed by name');
    const originalReport=state.report,originalHighlights=new Set(state.highlightedOrderRows);
    const syntheticItems=Array.from({length:512},(_,index)=>({
      excelRow:1000+index,sku:`SYN-${index}`,barcode:`SYN-BAR-${index%32}`,name:`ЭкспериментальныйКлюч${index%32}`,
      closingStock:index%2?7:0,supplier:'ООО "ТД Комплект"',
    }));
    syntheticItems.push({excelRow:9999,sku:'OTHER',barcode:'SYN-OTHER',name:'Позиция другого поставщика',closingStock:0,supplier:'ООО Другой'});
    state.stockBaseMatchCache.clear();
    state.report={...originalReport,items:syntheticItems};
    state.highlightedOrderRows.clear();
    let reconciliationYielded=false;
    const uiTimer=setTimeout(()=>{reconciliationYielded=true;},0);
    assert.equal(await reconcileStockBaseAgainstReport(),true,'large catalog comparison completes');
    clearTimeout(uiTimer);
    assert.ok(reconciliationYielded,'long comparisons yield to the UI instead of blocking it');
    assert.equal(state.stockBaseUnavailableRows.size,512,'all ТД Комплект rows participate, independent of highlight and statement stock');
    assert.equal(state.stockBaseMatchCache.size,32,'exact barcode lookup results are cached by normalized barcode');
    state.report=originalReport;state.highlightedOrderRows=originalHighlights;
    assert.equal(await reconcileStockBaseAgainstReport(),true,'the original statement can be reconciled again');
    refreshStockBasePresentation();
    assert.ok(d.querySelector('.stock-mode-controls').classList.contains('stock-base-active'),'the warehouse hint mode indicates that base comparison is active');
    const nameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    assert.ok(nameCell.classList.contains('stock-base-unavailable'),'unavailable nomenclature is highlighted for ТД Комплект');
    const pop=d.getElementById('warehouseStockPopover');
    const otherSupplierCell=d.querySelector('#tableBody [data-stock-row="9"]');
    assert.ok(otherSupplierCell,'the non-ТД Комплект statement row remains visible');
    assert.ok(!otherSupplierCell.classList.contains('stock-base-unavailable'),'other suppliers are excluded from base comparison');
    assert.ok(state.stockBaseUnavailableRows.has(11),'an exact barcode miss is unavailable even when no name analogue exists');
    otherSupplierCell.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'another supplier does not open the base popup');
    d.querySelector('#tableBody [data-stock-row="11"] [data-edit-name="11"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hovering a red unavailable row always opens the base popup');
    assert.match(pop.textContent,/совпадений выше порога 80% не найдено/i,'the popup explains when no analogue passes the threshold');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,0);
    const defaultNameInput=d.querySelector('#tableBody [data-stock-row="8"] [data-edit-name="8"]');
    defaultNameInput.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hovering a red name input shows its base suggestions');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,5,'the default popup presents five best replacement options');
    assert.ok(pop.querySelector('table.stock-base-options'),'base suggestions use the same table-style popover as similar products');

    const percentInput=d.getElementById('stockSimilarityPercent');
    assert.match(percentInput.title,/штрихкоду/i,'the percentage control explains that availability is verified by exact barcode');
    const setPercent=value=>{percentInput.value=String(value);percentInput.dispatchEvent(new w.Event('input',{bubbles:true}));};
    assert.ok(state.stockBaseUnavailableRows.has(10),'barcode availability is independent of the name threshold');
    state.stockSimilarityPercent=79;
    const aboveThreshold=stockBaseSuggestions(items[2]);
    assert.equal(aboveThreshold.items.length,1,'a name analogue strictly above the threshold is offered');
    assert.equal(aboveThreshold.total,1);
    assert.equal(aboveThreshold.items[0].score,80);
    state.stockSimilarityPercent=80;
    setPercent(79);
    await waitForReconcile();
    assert.ok(state.stockBaseUnavailableRows.has(10),'lowering the threshold does not alter exact barcode availability');
    const fuzzyCell=d.querySelector('#tableBody [data-stock-row="10"]');
    fuzzyCell.querySelector('[data-edit-name="10"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'a fuzzy name analogue appears below the configured threshold');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,1);
    setPercent(80);
    await waitForReconcile();
    assert.ok(state.stockBaseUnavailableRows.has(10),'a name threshold change cannot override a missing exact barcode');
    d.querySelector('#tableBody [data-stock-row="10"] [data-edit-name="10"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'a red row still opens its popup when the only analogue equals the threshold');
    assert.match(pop.textContent,/совпадений выше порога 80% не найдено/i,'below-threshold candidates are explained but never selectable');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,0,'below-threshold candidates are never selectable');

    const suggestionCountInput=d.getElementById('inpStockBaseSuggestionCount');
    const allMainSuggestions=stockBaseSuggestions(items[0]);
    assert.equal(allMainSuggestions.total,6,'the total count includes matches beyond the display limit');
    assert.equal(allMainSuggestions.items.length,5,'the default setting shows five best analogues');
    prepareStockBaseCatalog([...catalog,{id:10,name:'Электрический кабельный',vendorCode:'PREFIX-ALT',barcode:'0460001234510',priceWholesale:19,warehouseAll:'4',available:true}]);
    assert.ok(stockBaseSuggestions({name:'Электр кабел'}).items.some(candidate=>candidate.id===10),'prefix-equivalent words are indexed as possible analogues, as in «Похожий товар»');
    prepareStockBaseCatalog(catalog);
    const paramsCallsBefore=calls.filter(call=>call.path==='api/params').length;
    const setSuggestionCount=async value=>{
      suggestionCountInput.value=String(value);
      suggestionCountInput.dispatchEvent(new w.Event('input',{bubbles:true}));
      suggestionCountInput.dispatchEvent(new w.Event('change',{bubbles:true}));
      await new Promise(resolve=>setTimeout(resolve,300));
    };
    await setSuggestionCount(2);
    assert.equal(state.stockBaseSuggestionCount,2);
    assert.equal(stockBaseSuggestions(items[0]).items.length,2,'the saved count limits visible analogues');
    const savedCount2=calls.filter(call=>call.path==='api/params').at(-1);
    assert.ok(savedCount2,'changing the best-analogs count is saved through the parameters endpoint');
    assert.equal(JSON.parse(savedCount2.options.body).stockBaseSuggestionCount,2);
    await setSuggestionCount(6);
    assert.equal(state.stockBaseSuggestionCount,6);
    assert.equal(stockBaseSuggestions(items[0]).items.length,6);
    assert.ok(calls.filter(call=>call.path==='api/params').length>=paramsCallsBefore+2);

    const currentOtherSupplierCell=d.querySelector('#tableBody [data-stock-row="9"]');
    currentOtherSupplierCell.querySelector('[data-edit-name="9"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'hovering another supplier never opens base suggestions');
    const currentNameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    const input=currentNameCell.querySelector('[data-edit-name="8"]');
    input.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hover opens the base comparison suggestions');
    assert.match(pop.textContent,/Нет в наличии по базе/);
    assert.match(pop.textContent,/Всего 6 вариантов/,'the option count is the total number of matches');
    assert.match(pop.textContent,/Показаны 6 лучших/);
    const choices=[...pop.querySelectorAll('[data-stock-base-product]')];
    assert.equal(choices.length,6,'the configured limit controls how many best analogues are rendered');
    const replacement=choices.find(button=>Number(button.dataset.stockBaseProduct)===2);
    assert.ok(replacement,'the available replacement is suggested while zero-stock matches are excluded');
    replacement.click();
    await wait();
    await waitForReconcile();
    assert.equal(calls.filter(call=>call.path==='api/stock-base/replace').length,1);
    assert.equal(state.rowMap.get(8).name,'Кабель медный силовой 3x2.5');
    assert.equal(state.rowMap.get(8).sku,'000-ALT');
    assert.equal(state.rowMap.get(8).barcode,'0460007654321','replacement updates the barcode to the selected catalog item');
    assert.equal(state.rowMap.get(8).purchasePrice,13.4);
    assert.ok(!d.querySelector('#tableBody [data-stock-row="8"]').classList.contains('stock-base-unavailable'),'matched in-stock replacement is no longer red');
    assert.ok(state.hasUnsavedChanges,'replacement marks the statement as modified');

    baseButton.click();
    assert.equal(state.stockBaseMode,false);
    assert.ok(!d.querySelector('.stock-mode-controls').classList.contains('stock-base-active'));

    prepareStockBaseCatalog(catalog.map(item=>({...item,barcode:''})));
    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true,'a catalog without barcode columns still allows base comparison mode');
    assert.match(d.getElementById('toast').textContent,/в базе нет заполненных штрихкодов.*точные совпадения не определены/i,'the interface warns when exact barcode matching is unavailable');
    baseButton.click();

    const selectedFile=new w.File(['XLSX'], 'custom.xlsx', {type:'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
    await w.__stockBase.uploadStockBaseFile(selectedFile);
    const uploadCall=calls.find(call=>call.path==='api/stock-base/upload');
    assert.ok(uploadCall,'selecting a custom base reaches the upload endpoint');
    assert.equal(uploadCall.options.body.get('file').name,'custom.xlsx');
    assert.equal(state.stockBaseFileName,'custom.xlsx');
    assert.equal(state.stockBaseRecords.length,0,'the previous client-side catalog is discarded after upload');
    assert.match(d.getElementById('toast').textContent,/custom\.xlsx.*ТД Комплект/);
    assert.equal(uploadButton.textContent,'Загрузить базу','successful upload does not replace the button label');
    assert.equal(baseStatus.textContent,'База сохранена','upload confirmation stays visible outside the menu item');
    assert.match(uploadButton.title,/custom\.xlsx/);

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true,'the existing «База» mode loads the newly uploaded catalog');
    const activeUpload=new w.File(['XLSX'], 'updated.xlsx', {type:'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
    await w.__stockBase.uploadStockBaseFile(activeUpload);
    assert.equal(state.stockBaseMode,true,'replacing the base while comparison is active refreshes that mode');
    assert.equal(state.stockBaseFileName,'updated.xlsx');
    assert.equal(state.stockBaseRecords.length,catalog.length);
    console.log('Stock-base UI and upload tests passed');
  }catch(error){
    console.error(error);
    process.exitCode=1;
  }finally{dom.window.close();}
})();
