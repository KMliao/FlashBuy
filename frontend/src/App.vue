<script setup>
import {ref,computed,onMounted,onUnmounted} from 'vue'
import {Zap,Search,ArrowUpRight,ShoppingBag,X,Sparkles,Clock3,LogOut,UserRound,ChevronRight} from 'lucide-vue-next'
import ProductArt from './ProductArt.vue'

const token=ref(sessionStorage.getItem('flashbuy')||'')
const data=ref({products:[],activities:[],tasks:[],orders:[],snapshot:{}})
const user=computed(()=>data.value.user)
const tab=ref('好物广场'), modal=ref(''), filter=ref('全部'), query=ref(''), detail=ref(null)
const name=ref(''),password=ref(''),text=ref(''),draft=ref(''),dialog=ref([])
const busy=ref(false),warning=ref(''),toast=ref(''),time=ref(Date.now()),offline=ref(false)
const publication=ref({product:'onyx',stock:5,delay:120})
let offset=0,refreshing=false,tick,poll,noticeTimer,generation=0
const money=n=>'¥'+(n/100).toLocaleString('zh-CN')
const date=t=>new Date(t).toLocaleString('zh-CN',{month:'numeric',day:'numeric',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false})
function countdown(t){
 const n=Math.max(0,Math.ceil((t-time.value)/1000))
 return [Math.floor(n/3600),Math.floor(n/60)%60,n%60].map(x=>String(x).padStart(2,'0')).join(':')
}
function note(s){toast.value=s;clearTimeout(noticeTimer);noticeTimer=setTimeout(()=>toast.value='',3200)}
function reset(){dialog.value=[];draft.value='';text.value='';warning.value=''}
function open(which){warning.value='';modal.value=which;password.value=''}
function clearSession(){
 generation++;token.value='';sessionStorage.removeItem('flashbuy')
 data.value={products:[],activities:[],orders:[],tasks:[],snapshot:{}}
 tab.value='好物广场';reset();open('')
}
async function api(path,body){
 const gen=generation
 const res=await fetch(path,{method:body?'POST':'GET',headers:token.value?{Authorization:'Bearer '+token.value}:{},body:body?new URLSearchParams(body):undefined,signal:AbortSignal.timeout(42000)})
 const j=await res.json()
 if(gen!==generation)throw Error('身份已切换')
 if(res.status===401){clearSession();open('登录')}
 if(!res.ok)throw Error(j.error||'操作失败')
 return j
}
async function refresh(){
 if(refreshing)return
 refreshing=true
 try{
 const j=await api(token.value?'/api/state':'/catalog')
 data.value=j;offset=j.now-Date.now();time.value=j.now;offline.value=false
 }catch(e){offline.value=true;if(modal.value==='登录')warning.value='请重新登录'}
 finally{refreshing=false}
}
async function run(action){
 if(busy.value)return
 busy.value=true;warning.value=''
 try{await action()}catch(e){if(modal.value)warning.value=e.message;else note(e.message)}
 finally{busy.value=false}
}
function sign(){run(async()=>{
 const j=await api(modal.value==='注册'?'/register':'/login',{name:name.value,password:password.value})
 generation++;token.value=j.token;sessionStorage.setItem('flashbuy',j.token);open('');await refresh();note('欢迎，'+j.user.Name)
})}
function logout(){run(async()=>{await api('/api/logout',{});clearSession();await refresh()})}
function go(t){if(t!=='好物广场'&&!user.value){open('登录');return}tab.value=t;window.scrollTo(0,0)}
function assistant(a){
 if(!user.value){open('登录');return}
 if(a){reset();text.value='帮我预约 #'+a.ID+' 的'+a.Product}
 open('智能预约')
}
function ask(){run(async()=>{
 const q=text.value.trim();if(!q)return
 draft.value=''
 const j=await api('/api/chat',{text:q,reset:dialog.value.length?0:1})
 dialog.value.push({q,a:j.message});text.value='';draft.value=j.draft||''
})}
function act(action,params){run(async()=>{
 const j=await api('/api/'+action,params)
 open('');if(action==='confirm'){reset();go('我的预约')}
 if(action==='create'){go('好物广场');filter.value='全部';query.value=''}
 if(action==='buy'&&j.message==='排队处理中')go('我的订单')
 note(j.message||'场次 #'+j.ID+' 已发布');await refresh()
})}
function inspect(p){run(async()=>{detail.value=await api('/products/'+p.SKU);open('商品详情')})}
const products=computed(()=>data.value.products.filter(p=>(filter.value==='全部'||p.Category===filter.value)&&(p.Name+p.Spec).includes(query.value.trim())))
const sessions=p=>data.value.activities.filter(a=>a.ProductID===p.ID)
const stock=a=>data.value.snapshot.stocks?.[a.ID]
const activityById=id=>[...data.value.activities,...(data.value.history||[])].find(a=>a.ID===id)
const product=id=>activityById(id)?.Product||'场次 #'+id
const pending=computed(()=>(data.value.snapshot.mine||[]).filter(id=>!data.value.orders?.some(o=>o.Aid===id)))
const live=p=>sessions(p).find(a=>a.Start<=time.value&&time.value<a.End&&stock(a)>0)
function manual(a){
 if(!user.value){open('登录');return}
 if(a.Start<=time.value&&time.value<a.End)act('buy',{id:a.ID})
}
function confirmClose(o){if(window.confirm('取消后不能再抢同场，确认取消订单？'))act('close',{id:o.ID})}
onMounted(()=>{refresh();poll=setInterval(refresh,2000);tick=setInterval(()=>time.value=Date.now()+offset,500)})
onUnmounted(()=>{clearInterval(poll);clearInterval(tick);clearTimeout(noticeTimer)})
</script>

<template>
<header><div class="wrap nav">
 <button class="brand" @click="go('好物广场')"><i><Zap fill="currentColor" :size="19"/></i>FlashBuy</button>
 <nav><button v-for="t in ['好物广场','我的预约','我的订单',...(user?.Admin?['场次管理']:[])]" :class="{active:tab===t}" @click="go(t)">{{t}}</button></nav>
 <div v-if="user" class="account"><UserRound :size="16"/>{{user.Name}} · #{{user.ID}}<button @click="logout" title="退出登录"><LogOut :size="17"/></button></div>
 <button v-else class="dark" @click="open('登录')">登录 / 注册</button>
</div></header>
<main class="wrap">
<p v-if="offline" class="error">连接中断，正在同步最新数据…</p>
<template v-if="tab==='好物广场'">
 <section class="hero">
  <div><small><Sparkles :size="15"/> 智能预约助手</small><h1>好物开抢，不必守时。</h1>
  <p>告诉我想买什么、哪场开抢，确认后到点自动参与。</p>
  <button class="lime" @click="assistant()">AI 自动预约 <ArrowUpRight :size="17"/></button></div>
  <div class="dial"><b></b><i></i><Zap fill="currentColor" :size="64"/></div>
 </section>
 <div class="bar"><h2>限时好物</h2><label class="search"><Search :size="17"/><input v-model="query" placeholder="搜索商品或规格"></label></div>
 <div class="filters"><button v-for="k in ['全部',...new Set(data.products.map(p=>p.Category))]" @click="filter=k" :class="{selected:k===filter}">{{k}}</button></div>
 <div class="cards">
 <article v-for="p in products" :key="p.SKU">
  <button class="picture" @click="inspect(p)"><ProductArt :sku="p.SKU"/><span>{{p.Category}}</span></button>
  <div class="body"><button class="title" @click="inspect(p)">{{p.Name}} <ChevronRight :size="18"/></button>
  <p>{{p.Spec}}</p><div class="price">{{money(p.Price)}} <del>{{money(p.ListPrice)}}</del></div>
  <div class="row"><span class="muted">{{sessions(p).length?sessions(p).length+' 个场次':'暂无活动'}}</span><button :class="live(p)?'dark':'soft'" @click="inspect(p)">{{live(p)?'手动抢购':'查看详情'}}</button></div>
  </div>
 </article></div>
 <p class="empty" v-if="!products.length">暂无匹配商品，试试其他关键词。</p>
</template>
<template v-else>
<h2>{{tab}}</h2>
<section class="panel" v-if="tab==='我的预约'">
 <div class="row line" v-for="t in data.tasks"><div><strong>{{product(t.Aid)}} · #{{t.Aid}}</strong><p>{{date(t.Due)}} 开抢<span v-if="activityById(t.Aid)"> · 活动价 {{money(activityById(t.Aid).Price)}}</span></p></div>
 <span>{{t.Status}}</span><button v-if="t.Status==='已预约'" class="soft" @click="act('cancel',{id:t.ID})">取消预约</button></div>
 <div class="empty" v-if="!data.tasks?.length"><Clock3/>还没有预约<button class="dark" @click="assistant()">开始预约</button></div>
</section>
<section v-if="tab==='我的订单'" class="panel">
 <div class="line" v-for="id in pending">{{product(id)}} · 排队处理中</div>
 <div class="row line" v-for="o in data.orders"><div><strong>{{product(o.Aid)}} · {{money(o.Price)}}</strong><p>订单 {{o.ID}} · {{o.Status}}</p></div>
 <template v-if="o.Status==='待支付'&&o.Expires>time"><span>剩余 {{countdown(o.Expires)}}</span><button @click="confirmClose(o)">取消订单</button><button class="dark" @click="act('pay',{id:o.ID})">模拟支付</button></template></div>
 <div class="empty" v-if="!pending.length&&!data.orders?.length"><ShoppingBag/>暂无订单<button class="dark" @click="go('好物广场')">去逛逛</button></div>
</section>
<section v-if="tab==='场次管理'&&user?.Admin" class="panel">
 <p>待调度 {{data.snapshot.waiting}}　执行中 {{data.snapshot.running}}　待落库与清理 {{data.snapshot.pending}}</p>
 <form @submit.prevent="act('create',publication)" class="row line">
 <label>商品<select v-model="publication.product"><option v-for="p in data.products" :value="p.SKU">{{p.Name}}</option></select></label>
 <label>库存<input type="number" min="1" max="10000" v-model="publication.stock" required></label>
 <label>延后开抢（秒）<input type="number" min="0" max="86400" v-model="publication.delay" required></label>
 <button class="dark" :disabled="busy">发布场次</button></form>
 <div class="row line" v-for="a in data.activities"><strong>#{{a.ID}} {{a.Product}}</strong><span>{{date(a.Start)}} 开始</span><span>可抢 {{stock(a)??'—'}} / 数据库 {{a.Stock}}</span></div>
</section>
</template>
<footer>FlashBuy　·　本地演示　每场限购一件，预约不保证抢到。支付仅作模拟。</footer>
</main>
<div class="overlay" v-if="modal" @click.self="!busy&&open('')">
<section class="dialog" role="dialog" aria-modal="true" :aria-label="modal">
<div class="row"><h2>{{modal}}</h2><button aria-label="关闭" :disabled="busy" @click="open('')"><X/></button></div>
<form v-if="['登录','注册'].includes(modal)" class="form" @submit.prevent="sign">
<label>用户名<input v-model.trim="name" autocomplete="username" placeholder="2–20 位中文、字母、数字或 _ -" required maxlength="20"></label>
<label>密码<input v-model="password" type="password" :autocomplete="modal==='登录'?'current-password':'new-password'" placeholder="至少 8 个字符" minlength="8" required></label>
<button :disabled="busy" class="dark">{{modal}}</button>
<button type="button" @click="open(modal==='登录'?'注册':'登录')">{{modal==='登录'?'还没有账号？立即注册':'已有账号？去登录'}}</button></form>
<template v-if="modal==='商品详情'">
<ProductArt :sku="detail.SKU"/><h2>{{detail.Name}} · {{money(detail.Price)}}</h2>
<p>{{detail.Spec}}<br>{{detail.Description}}</p>
<p v-if="!sessions(detail).length">暂未排期，请稍后再来。</p>
<div class="row line" v-for="a in sessions(detail)" :key="a.ID"><div><strong>#{{a.ID}} · {{date(a.Start)}} 开始</strong>
<p>余 {{stock(a)??'—'}} 件 · {{a.Start>time?'距开抢 '+countdown(a.Start):'距结束 '+countdown(a.End)}}</p></div>
<div class="row">
<button v-if="a.Start>time" class="soft" :disabled="busy||!stock(a)" @click="assistant(a)">AI 自动预约</button>
<button class="dark" :disabled="busy||!stock(a)||a.Start>time||a.End<=time" @click="manual(a)">{{stock(a)==null?'暂不可用':!stock(a)?'已售罄':a.End<=time?'已结束':a.Start>time?'手动抢购 · 未开抢':'立即抢购'}}</button>
</div></div>
<p v-if="sessions(detail).length">手动抢购无需预约，倒计时结束后直接点击「立即抢购」。AI 预约经确认后会自动参与。</p>
</template>
<template v-if="modal==='智能预约'">
<p v-if="!data.mode">预约助手暂不可用，开抢后可手动抢购。</p>
<div v-for="line in dialog"><p class="bubble">{{line.q}}</p><p>{{line.a}}</p></div>
<form v-if="data.mode" class="form" @submit.prevent="ask"><textarea v-model="text" placeholder="例如：帮我预约银色手机" maxlength="300" :required="!draft"></textarea>
<button v-if="draft&&!text" type="button" :disabled="busy" class="dark" @click="act('confirm',{draft})">核对无误，确认预约</button>
<button v-else class="dark" :disabled="busy">{{busy?'正在处理…':'发送需求'}}</button>
<button type="button" :disabled="busy" @click="reset">新对话</button></form>
</template>
<p class="error" v-if="warning">{{warning}}</p>
</section></div>
<div role="status" class="toast" v-if="toast">{{toast}}</div>
</template>
