const http = require("http");
const seen = new Map();
let id = 0;
http
  .createServer(async (q, r) => {
    let buf = [];
    for await (const b of q) buf.push(b);
    let b = Buffer.concat(buf),
      x = {};
    try {
      x = JSON.parse(b);
    } catch {}
    const uid = "native_" + ++id;
    let url = q.url.split("?")[0];
    let tag = b.toString().match(/MX[01]{3}x[0-9]+x[OAGX]+/)?.[0] || "other";
    let path = tag.split("x")[2] || "";
    let code = url.includes("/models/")
      ? "G"
      : url.endsWith("/messages")
        ? "A"
        : "O";
    let n = seen.get(tag) || 0;
    seen.set(tag, n + 1);
    let status =
      n === path.length - 1 ? 200 : path[n] === path[n + 1] ? 502 : 503;
    if (path.endsWith("X")) status = 503;
    if (tag === "other") status = 400;
    console.log(
      JSON.stringify({
        uid,
        tag,
        code,
        num: n + 1,
        url,
        bytes: b.length,
        stream: x.stream,
        status,
      }),
    );
    if (status !== 200) {
      r.writeHead(status, {
        "content-type": "application/json",
        "x-request-id": uid,
      });
      return r.end(
        JSON.stringify({
          error: {
            type: "server_error",
            code: status,
            message: "fixture unavailable",
            status: "UNAVAILABLE",
          },
        }),
      );
    }
    r.setHeader("content-type", "application/json");
    r.setHeader("x-request-id", uid);
    r.setHeader("request-id", uid);
    const end = (o) => r.end(JSON.stringify(o));
    const events = (objects) => {
      r.setHeader("content-type", "text/event-stream");
      r.end(
        objects
          .map(
            (o) =>
              (o.type ? "event: " + o.type + "\n" : "") +
              "data: " +
              JSON.stringify(o) +
              "\n\n",
          )
          .join(""),
      );
    };
    if (url.includes("/images/"))
      return end({
        created: 1788880000,
        data: [{ b64_json: "iVBORw0KGgo=" }],
        usage: { input_tokens: 22, output_tokens: 15, total_tokens: 37 },
      });
    if (url.endsWith("/embeddings"))
      return end({
        object: "list",
        data: [{ object: "embedding", index: 0, embedding: [0, 1] }],
        model: x.model,
        usage: { prompt_tokens: 10, total_tokens: 10 },
      });
    if (url.includes("/models/")) {
      let o = {
        candidates: [
          {
            content: { role: "model", parts: [{ text: "Hi" }] },
            finishReason: "STOP",
            index: 0,
          },
        ],
        usageMetadata: {
          promptTokenCount: 10,
          candidatesTokenCount: 1,
          totalTokenCount: 11,
        },
        modelVersion: "gemini-2.5-flash",
        responseId: uid,
      };
      return url.includes("streamGenerate") ? events([o]) : end(o);
    }
    if (url.endsWith("/messages")) {
      let m = {
        id: "msg_" + uid,
        type: "message",
        model: x.model,
        role: "assistant",
        content: [{ type: "text", text: "Hi" }],
        stop_reason: "end_turn",
        usage: { input_tokens: 10, output_tokens: 1 },
      };
      if (x.stream)
        return events([
          {
            type: "message_start",
            message: { ...m, content: [], stop_reason: null },
          },
          {
            type: "content_block_start",
            index: 0,
            content_block: { type: "text", text: "" },
          },
          {
            type: "content_block_delta",
            index: 0,
            delta: { type: "text_delta", text: "Hi" },
          },
          { type: "content_block_stop", index: 0 },
          {
            type: "message_delta",
            delta: { stop_reason: "end_turn" },
            usage: { output_tokens: 1 },
          },
          { type: "message_stop" },
        ]);
      return end(m);
    }
    const obj = {
      id: "resp_" + uid,
      object: "response",
      model: x.model,
      status: "completed",
      output: [
        {
          type: "message",
          role: "assistant",
          content: [{ type: "output_text", text: "ok" }],
        },
      ],
      usage: { input_tokens: 100, output_tokens: 10, total_tokens: 110 },
    };
    return x.stream
      ? events([
          {
            type: "response.created",
            response: {
              ...obj,
              status: "in_progress",
              output: [],
              usage: undefined,
            },
          },
          {
            type: "response.output_item.added",
            output_index: 0,
            item: { ...obj.output[0], content: [] },
          },
          {
            type: "response.output_text.delta",
            output_index: 0,
            content_index: 0,
            delta: "ok",
          },
          {
            type: "response.output_item.done",
            output_index: 0,
            item: obj.output[0],
          },
          { type: "response.completed", response: obj },
        ])
      : end(obj);
  })
  .listen(9000);
