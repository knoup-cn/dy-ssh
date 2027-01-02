import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
// The host iframe has an opaque origin and its proxy does not send CORS headers.
// Serve a classic IIFE bundle instead of an ES module requiring CORS.
export default defineConfig({
  plugins:[react(),{
    name:'dockyard-classic-script',
    closeBundle(){
      const file=resolve('dist/index.html');
      const html=readFileSync(file,'utf8').replace('<!-- dockyard-bridge -->','<script src="dockyard-bridge.js"></script>').replace(/type="module"\s*/g,'defer ').replace(/\s+crossorigin(?:="[^"]*")?/g,'');
      writeFileSync(file,html);
    }
  }],
  base:'./',
  build:{modulePreload:false,rollupOptions:{output:{format:'iife',inlineDynamicImports:true}}}
});
