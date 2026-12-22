// Registers the model localcode is serving as a Pi provider, for one session.
//
// Loaded by `localcode pi` with `-e`, which passes what the running server reports in the
// environment. Nothing is written to ~/.pi, so a plain `pi` is unchanged.
export default function (pi) {
  const { LOCALCODE_ENDPOINT, LOCALCODE_MODEL, LOCALCODE_CONTEXT, LOCALCODE_SEARCH } = process.env;
  if (!LOCALCODE_ENDPOINT || !LOCALCODE_MODEL || !(Number(LOCALCODE_CONTEXT) > 0)) {
    throw new Error("served.js reads LOCALCODE_ENDPOINT, LOCALCODE_MODEL and LOCALCODE_CONTEXT: start it with `localcode pi`");
  }
  // Qwen4's template takes these four efforts and raises on any other. Another model gets
  // its thinking switched on or off and no effort named.
  const qwen4 = /qwen4/i.test(LOCALCODE_MODEL);
  const context = Number(LOCALCODE_CONTEXT);
  pi.registerProvider("localcode", {
    baseUrl: `${LOCALCODE_ENDPOINT}/v1`,
    api: "openai-completions",
    apiKey: "local", // the server checks none, and Pi expects one
    models: [
      {
        id: LOCALCODE_MODEL,
        name: `${LOCALCODE_MODEL} (localcode)`,
        reasoning: true,
        input: ["text"],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
        contextWindow: context,
        // A reply's thinking counts against this, and Pi ends the session at a reply cut off:
        // capped at 32,768, Qwen4 at high effort lost a task of five packages that way.
        maxTokens: Math.floor(context / 4),
        ...(qwen4 && {
          thinkingLevelMap: { off: "off", minimal: null, low: "low", medium: null, high: "high", xhigh: "xhigh" },
        }),
        compat: {
          supportsStore: false,
          supportsDeveloperRole: false,
          maxTokensField: "max_tokens",
          ...(qwen4
            ? { thinkingFormat: "chat-template", chatTemplateKwargs: { reasoning_effort: { $var: "thinking.effort" } } }
            : { thinkingFormat: "qwen-chat-template" }),
        },
      },
    ],
  });
  if (LOCALCODE_SEARCH) pi.registerMcpServer("exa", { url: LOCALCODE_SEARCH });
}
