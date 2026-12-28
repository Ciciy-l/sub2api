// Real middleware on synthetic accounts in the disposable network only.
const assert = require("node:assert/strict");
const { password, scoped, mode, id, bytes, old } = JSON.parse(
  require("node:fs").readFileSync(0, "utf8"),
);
const root = "http://app:8080/api/v1";
async function api(path, headers, data) {
  const response = await fetch(root + path, {
    headers,
    method: data ? "POST" : "GET",
    body: data && JSON.stringify(data),
    signal: AbortSignal.timeout(5000),
  });
  assert.equal(response.status, 200, path + " HTTP " + response.status);
  return (await response.json()).data;
}
async function login(name) {
  const result = await api(
    "/auth/login",
    { "content-type": "application/json" },
    { email: name + "@example.invalid", password },
  );
  assert.ok(result.access_token, "Expected fixture login");
  return { authorization: "Bearer " + result.access_token };
}
async function verify() {
  const owner = await login("fixture");
  const admin = await login("full");
  const check = (row, allowed) => {
    assert.ok(row && row.id === id);
    if (allowed) assert.equal(row.request_body_bytes, bytes);
    else assert.ok(!Object.hasOwn(row, "request_body_bytes"));
    for (const field of ["upstream_attempts", "upstream_request_body_bytes"])
      assert.ok(!Object.hasOwn(row, field));
  };
  const enabled = mode.startsWith("1");
  const page = await api("/usage?page=1&page_size=100", owner);
  check(
    page.items.find((r) => r.id === id),
    enabled,
  );
  // Fresh admin identities have not acknowledged any legal document.
  // Assert the real guard. Projection coverage lives in view and handler tests.
  for (const headers of [admin, { "x-api-key": scoped }]) {
    const res = await fetch(root + "/admin/usage", {
      headers,
      signal: AbortSignal.timeout(5000),
    });
    assert.equal(res.status, 423);
    assert.equal((await res.json()).code, "ADMIN_COMPLIANCE_ACK_REQUIRED");
  }
  check(await api("/usage/" + id, owner), enabled);
  if (old)
    assert.ok(
      !Object.hasOwn(await api("/usage/" + old, owner), "request_body_bytes"),
    );
  console.log(
    "API mode=%s row=%d bytes=%d user/detail OK admin+scoped=423 old=%d",
    mode,
    id,
    bytes,
    old,
  );
}
verify().catch((e) => {
  console.error(e.message);
  process.exitCode = 1;
});
