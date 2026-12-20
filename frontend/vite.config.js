import {defineConfig} from 'vite'
import vue from '@vitejs/plugin-vue'
export default defineConfig({
  plugins:[vue()],
  base:'/assets/',
  build:{outDir:'../internal/app/web',emptyOutDir:true},
  server:{proxy:Object.fromEntries(['/api','/catalog','/products','/register','/login'].map(p=>[p,'http://127.0.0.1:8090']))}
})
