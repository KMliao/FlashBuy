<script setup>
import { useId } from 'vue'
defineProps({ sku: String })
const id = useId()
const paint = name => 'url(#' + id + name + ')'
const finishes = {
  pearl:['#fff','#eff1f5','#bbc2cb'],
  steel:['#fcfcf9','#acb7c4','#707985'],
  ink:['#58616b','#252a32','#10141b'],
  sea:['#152d65','#20aab7','#b0f1db'],
  fire:['#23144d','#843ad6','#ff8051'],
  glass:['#101322','#375273','#070b14']
}
</script>

<template>
<svg viewBox="0 0 240 180" width="240" height="180">
  <defs>
    <linearGradient v-for="(colors,name) in finishes" :key="name" :id="id+name" x2=".7" y2="1">
      <stop v-for="(c,i) in colors" :key="i" :offset="i/2" :stop-color="c"/>
    </linearGradient>
  </defs>
  <g v-if="sku==='keys'||sku==='silent'" transform="rotate(-13 120 90)">
    <rect x="20" y="52" width="200" height="84" rx="9" :fill="sku==='keys'?'#658783':'#89929c'"/>
    <rect x="20" :y="sku==='keys'?44:49" width="200" height="84" rx="9" :fill="paint(sku==='keys'?'pearl':'steel')"/>
    <g v-for="r in 6" :key="r" :transform="'translate(26 '+((sku==='keys'?37:43)+r*12)+')'">
      <template v-for="k in 15" :key="k">
        <g v-if="r!==6||k<6||k>10" :transform="'translate('+((k-1)*12.6)+' 0)'">
          <rect y="1" :width="r===6&&k===5?74:11" height="10" rx="2" fill="#818c96"/>
          <rect :width="r===6&&k===5?74:11" height="9" rx="2" :fill="sku==='silent'?'#f7f9fc':k===1&&r===1?'#ff8550':k===15||r===6?'#75b4ae':'white'"/>
          <path d="M4 4h3" stroke="#9ba6b1"/>
        </g>
      </template>
    </g>
  </g>
  <g v-else-if="sku==='mouse'||sku==='game'" :transform="'rotate('+(sku==='game'?22:-18)+' 120 90)'">
    <rect x="79" y="26" width="82" height="132" rx="40" fill="#27303c"/>
    <rect x="79" y="21" width="82" height="132" rx="40" :fill="paint(sku==='game'?'pearl':'ink')"/>
    <path d="M120 22V83M80 76Q120 92 160 76" stroke="#121926" fill="none"/>
    <rect x="113" y="40" width="14" height="29" rx="7" fill="#151820"/>
    <rect x="116" y="43" width="8" height="21" rx="4" :fill="sku==='game'?'#8b5bf5':'#8393a0'"/>
    <path v-if="sku==='game'" d="M105 108l15 10 15-10-15 20Z" fill="#8956e6"/>
    <circle v-else cx="120" cy="115" r="4" fill="#6bc9bc"/>
  </g>
  <g v-else-if="['book','pro','display','fast'].includes(sku)" :transform="['book','pro'].includes(sku)?'translate(12 9) scale(.9)':''">
    <rect x="109" y="115" width="22" height="34" :fill="paint(sku==='fast'?'ink':'steel')"/>
    <path d="M85 147H155L165 154H75Z" :fill="paint(sku==='fast'?'ink':'steel')"/>
    <rect x="25" y="24" width="190" height="116" rx="7" fill="#171924"/>
    <rect x="30" y="29" width="180" height="103" rx="3" :fill="paint(['pro','fast'].includes(sku)?'fire':'sea')"/>
    <path d="M30 114Q85 122 137 64Q171 28 210 50V132H30Z" fill="#fff" opacity=".26"/>
    <path d="M30 127Q128 55 161 86T210 45V132H30Z" fill="#18184c" opacity=".55"/>
    <circle cx="120" cy="136" r="1.5" fill="white"/>
    <g v-if="['book','pro'].includes(sku)">
      <path d="M25 139H215L235 161Q235 166 226 166H14Q5 166 5 161Z" :fill="paint(sku==='pro'?'ink':'steel')"/>
      <path d="M30 141H210L220 152H20Z" fill="#252934"/>
      <path d="M27 144H213M24 148H216" :stroke="sku==='pro'?'#ef74fa':'#939da3'" stroke-dasharray="8 2"/>
      <path d="M96 154h48l3 6H93Z" fill="#fff" opacity=".35"/>
    </g>
  </g>
  <g v-else-if="sku==='cam'||sku==='snap'" transform="rotate(-10 120 90)">
    <rect x="59" y="38" width="28" height="12" rx="4" fill="#444b56"/>
    <path v-if="sku==='snap'" d="M100 50L110 29H149L162 50Z" :fill="paint('steel')"/>
    <rect x="41" y="47" width="158" height="95" rx="15" :fill="paint('ink')"/>
    <g v-if="sku==='snap'">
      <rect x="41" y="44" width="158" height="25" rx="7" :fill="paint('steel')"/>
      <rect x="47" y="63" width="32" height="74" rx="10" fill="#20232b"/>
      <circle cx="94" cy="77" r="3" fill="#ff563c"/>
    </g>
    <g v-else>
      <rect x="50" y="61" width="56" height="55" rx="6" fill="#111520"/>
      <rect x="54" y="65" width="48" height="47" rx="3" :fill="paint('sea')"/>
      <circle cx="61" cy="72" r="3" fill="#ff5543"/>
      <path d="M55 127h21" stroke="#94b4bd" stroke-width="4" stroke-dasharray="2 2"/>
    </g>
    <g :transform="sku==='cam'?'translate(151 89) scale(.79)':'translate(133 96)'">
      <circle r="48" fill="#10141a" stroke="#767e83" stroke-width="2"/>
      <circle r="41" :fill="paint('ink')" stroke="#6b7886" stroke-dasharray="2 3"/>
      <circle r="32" :fill="paint('glass')" stroke="#0a0e19" stroke-width="6"/>
      <circle r="18" fill="#080d1b"/>
      <circle cx="-9" cy="-10" r="9" fill="#94ceff" opacity=".5"/>
      <circle cx="12" cy="11" r="4" fill="#9575ff"/>
    </g>
  </g>
  <g v-else-if="sku==='power'" transform="rotate(22 120 90)">
    <rect x="82" y="21" width="84" height="140" rx="18" :fill="paint('steel')"/>
    <rect x="76" y="19" width="84" height="137" rx="18" :fill="paint('pearl')"/>
    <rect x="89" y="31" width="58" height="18" rx="9" fill="#262e35"/>
    <path d="M99 40h39" stroke="#70f4cc" stroke-width="5" stroke-dasharray="7 4"/>
    <circle cx="118" cy="95" r="28" stroke="white" stroke-width="4" fill="none"/>
    <path d="M122 77l-15 20h10l-4 16 16-22h-10Z" fill="#a5adb5"/>
  </g>
  <g v-else-if="sku==='charger'" transform="rotate(-20 120 90)">
    <path d="M100 65V19h10v46M136 65V19h10v46" :fill="paint('steel')"/>
    <rect x="69" y="47" width="104" height="106" rx="21" :fill="paint('ink')"/>
    <rect x="69" y="45" width="96" height="99" rx="19" :fill="paint('ink')" stroke="#59616b"/>
    <rect v-for="y in [68,92]" :key="y" x="96" :y="y" width="42" height="13" rx="6" fill="#0c0e12" stroke="#808489"/>
    <path d="M104 75h26M104 99h26" stroke="#fc8a48" stroke-width="3"/>
    <text x="117" y="127" text-anchor="middle" font-size="12" fill="#ddd">65W</text>
  </g>
</svg>
</template>

<style scoped>
svg{position:relative;max-width:100%;filter:drop-shadow(5px 9px 6px #17233930)}
</style>
