<script setup>
import DeviceArt from './DeviceArt.vue'
defineProps({sku:String})
</script>
<template>
<div class="art" :class="sku" aria-hidden="true">
 <div class="shadow"></div>
 <div v-if="sku==='buds'" class="case"><i></i><i></i><b></b></div>
 <div v-else-if="sku==='watch'" class="strap"><div>10<span>08</span></div></div>
 <div v-else-if="sku==='speaker'" class="sound"><b>−　＋</b></div>
 <div v-else-if="['onyx','pearl','pad'].includes(sku)" class="phone"><b v-if="sku!=='pad'"><i></i><i></i></b><em></em></div>
 <DeviceArt v-else :sku="sku"/>
</div>
</template>
<style scoped>
.art{height:180px;display:grid;place-items:center;position:relative;overflow:hidden;background:linear-gradient(125deg,#e4e8ee,#f1f4f6)}
.silent,.snap,.display{background:#eee9df}.keys,.cam{background:#e2edeb}.game,.book{background:#ebe7f7}.pro,.fast{background:#e1e6f4}.power{background:#f8e9dd}
.shadow{position:absolute;bottom:13%;width:105px;height:11px;background:#26353b36;filter:blur(7px);border-radius:100%}
.phone{width:70px;height:137px;transform:rotate(-14deg);border-radius:15px;background:linear-gradient(145deg,#5a6067,#1f2429 75%);box-shadow:inset 0 0 0 2px #888c91,3px 2px 0 #252525,8px 12px 17px #16252b40;position:relative}
.phone b{display:grid;gap:3px;width:max-content;padding:4px;border-radius:15px;background:#161b20;margin:6px}
.phone i{width:16px;height:16px;border:2px solid #7d858f;border-radius:50%;background:radial-gradient(circle at 65% 35%,#7594a7,#0d1620 30%,#060807 58%,#3e454d)}
.phone em{position:absolute;top:50%;left:41%;width:14px;height:14px;transform:rotate(45deg);border-radius:50% 0;background:#9999}
.pearl{background:#eeeae5}.pearl .phone{background:linear-gradient(120deg,#fff,#b8bcc0);box-shadow:inset 0 0 0 2px #eee,3px 2px 0 #999,8px 12px 17px #16252b33}
.pad{background:#e1eaf6}.pad .phone{width:112px;height:144px;background:radial-gradient(ellipse at 90% 0%,#c6f6f7,#5fa2cf 38%,#204481 39%,#566fd6 70%,#bddffe 71%);border:5px solid #252832;transform:rotate(13deg)}.pad em{display:none}
.buds{background:#ece8fa}.case{width:102px;height:65px;margin-top:40px;background:linear-gradient(150deg,#fff 30%,#cccdd7);box-shadow:0 12px 20px #53537035,inset 0 -3px 4px #b6b4c3;border-radius:18px 18px 34px 34px;position:relative;transform:rotate(9deg)}
.case i{position:absolute;left:12px;top:-39px;width:35px;height:43px;border-radius:50%;background:radial-gradient(ellipse at 30% 40%,#232832 15%,#fff 18%,#eee 65%,#aaa);transform:rotate(-30deg)}
.case i+i{left:55px;transform:scaleX(-1) rotate(-30deg)}.case b{position:absolute;top:19px;left:49px;width:4px;height:4px;background:#48b983;border-radius:50%}
.watch{background:#e2eee2}.strap{display:grid;place-items:center;width:55px;height:150px;background:linear-gradient(90deg,#485f49,#86977b,#415340);border-radius:22px;transform:rotate(15deg)}
.strap div{width:77px;height:88px;margin-left:-11px;border:4px solid #828c7d;border-radius:25px;background:#16211e;color:#e8f196;font:bold 32px/.92 system-ui;text-align:center;padding-top:10px;box-shadow:5px 7px 10px #26353b36}.strap span{display:block;color:#81cca7}
.speaker{background:#fae9da}.sound{width:145px;height:79px;background:radial-gradient(#913921 1px,transparent 1.3px) 0 0/4px 4px,linear-gradient(#ffa15e,#ec6c37 55%,#ac3e1a);border-radius:25px;transform:rotate(-12deg);box-shadow:7px 6px 0 #ba5327,9px 15px 18px #72321a33;display:grid;place-items:center;color:white}
</style>
