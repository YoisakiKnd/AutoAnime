async function launch() {
  try {
    document.documentElement.classList.toggle("dark", localStorage.getItem("autoanime.appearance") === "dark");
  } catch { /* storage may be disabled */ }
  const go = new Go();
  const response = await fetch("app.wasm");
  if (!response.ok) throw new Error("app.wasm: HTTP " + response.status);
  const { instance } = WebAssembly.instantiateStreaming
    ? await WebAssembly.instantiateStreaming(response, go.importObject)
    : await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  const running = go.run(instance);
  document.querySelector("main").style.display = "none";
  await running;
  throw new Error("AutoAnime exited");
}

launch().catch(error => {
  console.error(error);
  const notice = document.querySelector("main");
  notice.className = "error";
  notice.style.display = "grid";
  notice.querySelector("p").textContent = "工作台启动失败，请刷新页面，或检查浏览器是否支持 WebAssembly 和 WebGL 2。";
  document.body.replaceChildren(notice);
});
