const fs = require("fs");
const rows = JSON.parse(fs.readFileSync("/cases.json", "utf8")).filter(
  (r) => r.combo === process.argv[2],
);
const batch = +process.argv[3];
async function run(r) {
  const { tag, route, stream, key } = r;
  const path = { cc: "chat/completions", msg: "messages", resp: "responses" }[
    route
  ];
  const content = tag + " 你好" + "界".repeat(+tag.split("x")[1] % 19);
  const body = JSON.stringify({
    model: "gpt-4o",
    stream: !!stream,
    ...(route === "resp"
      ? { input: content, max_output_tokens: 128 }
      : { messages: [{ role: "user", content }], max_tokens: 128 }),
  });
  const t = Date.now();
  let res = await fetch("http://app:8080/v1/" + path, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      "anthropic-version": "2023-06-01",
      "x-api-key": key,
      authorization: "Bearer " + key,
    },
    body,
    signal: AbortSignal.timeout(70000),
  });
  const out = await res.text();
  console.log(
    JSON.stringify({
      tag,
      route,
      stream,
      status: res.status,
      n: Buffer.byteLength(body),
      ms: Date.now() - t,
      rid: "client:" + res.headers.get("x-client-request-id"),
      error: res.ok ? "" : out.slice(0, 125),
      end: out.slice(-65),
      useful: out.includes("Hi") || out.includes("ok"),
    }),
  );
}
(async () => {
  for (let j = 0; j < rows.length; j += batch)
    await Promise.all(rows.slice(j, j + batch).map(run));
})();
