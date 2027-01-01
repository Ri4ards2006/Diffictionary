// Runs the server as WebAssembly inside the page; see cmd/browser.
import "./wasm_exec.js";

const engine = new Promise((resolve, reject) => {
  globalThis.diffictionaryReady = resolve;
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("engine.wasm"), go.importObject)
    .then(({ instance }) => go.run(instance))
    .catch(reject);
});

export const ready = engine;

export async function send(method, path, body) {
  const { status, body: text } = (await engine)(method, "/" + path, body ?? "");
  return new Response(text, { status });
}
