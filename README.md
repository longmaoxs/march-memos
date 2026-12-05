<h1 align="center">march-memos</h1>

<p align="center"><strong>Simple note-taking for your everyday thoughts.</strong></p>

<p align="center">An open-source, self-hosted timeline for quick notes and longer Markdown entries. Keep your writing private, share selected spaces, and opt into AI recall when you want to search by meaning or ask questions grounded in the memos you can read.</p>

<p align="center">
  <a href="#quick-start"><strong>Run locally</strong></a> ·
  <a href="#optional-ai-recall">AI recall</a> ·
  <a href="#what-leaves-your-server">Privacy</a> ·
  <a href="#upstream-memos">Upstream Memos</a>
</p>

<p align="center">
  <img src="./assets/readme/timeline.png" width="100%" alt="march-memos timeline with a memo composer, tags, calendar, and Ask navigation">
</p>

<p align="center"><sub>The real timeline: write a thought, keep it in chronological context, and return to it through tags, search, or optional AI recall.</sub></p>

## What it does

- **Write at the speed of a thought.** A single line can be a complete memo, while longer entries support Markdown, tags, images, and the structure a bigger idea needs.
- **Keeps a timeline you control.** Memos stay with the day they were written. Spaces and tags connect related notes without turning your writing into a folder tree.
- **Share on your terms.** Keep a memo private, share it with people you know, or publish it on the web. In shared spaces, each person keeps their own memos.
- **Runs on your own server.** Your record lives in a database you operate, with API and MCP access for your scripts and tools.

## Optional AI recall

AI search and Ask are **off by default**. The timeline, Markdown, sharing, API, MCP, and ordinary word search all work without an AI provider.

AI search and Ask can be enabled independently. AI search requires an embedding model; Ask requires both an embedding model and a text-generation model.

- **AI search** finds memos about the same subject even when they use different words.
- **Ask your memos** retrieves relevant notes, answers from their content, and links the memos used as sources.

![Memos flow into an optional embedding model and local vector index, which power semantic search and grounded answers with linked sources](assets/readme/ai-recall.svg)

<p align="center"><sub>Conceptual data flow. The operating steps and privacy boundary are described below.</sub></p>

To configure AI, open **Settings > AI**, add a provider, choose the required models, then wait for the background index to catch up.

Indexing covers the whole instance. New or edited memos are indexed after they are saved, and changing the embedding model rebuilds the index for every memo.

### What leaves your server

| State | Data sent to the configured AI provider |
| --- | --- |
| AI search and Ask are off | No embedding-index or answer requests from these features |
| AI search is on | Memo text from the whole instance, including private memos, for embedding |
| Someone uses Ask | Their question and the relevant memo excerpts used for the answer |

> [!WARNING]
> Enabling AI search sends the text of **every memo on the instance, private memos included**, to the configured embedding provider. Ask sends the question and the relevant memo excerpts used for an answer to the configured text-generation provider.

Search and Ask are available to signed-in callers only. They apply the same memo visibility rules as the rest of the app, so access rules restrict both search results and answer sources; the AI index cannot widen visibility. Signed-out visitors cannot trigger these provider calls.

AI providers process data under their own terms. Choose a provider that matches your privacy requirements, or use a self-hosted OpenAI-compatible model server when the text should remain on infrastructure you control. The index contains derived embeddings, not a second copy of your memo text.

## Quick start

The AI changes are built from this repository. Build the web app first, then start the Go server:

```bash
cd web
pnpm install
pnpm release
cd ..
go run -buildvcs=true ./cmd/memos --port 8081
```

Open <http://localhost:8081> and create the first administrator account. Requires Go 1.27.4, Node 24, and pnpm 11.0.1 or their compatible newer versions.

For frontend development with hot reload, keep the server on port 8081 and run `cd web && pnpm dev` in another terminal. The dev server listens on <http://localhost:3001> and proxies API requests to the Go server.

## Upstream Memos

march-memos builds on [Memos](https://github.com/usememos/memos) and keeps its timeline, sharing model, API, and MCP ecosystem. The upstream demo, Docker images, release tags, documentation, and ecosystem projects describe upstream Memos unless stated otherwise. In particular, the upstream demo and `neosmemo/memos:stable` image do not include this branch's AI changes; build from source above to try them.

- [Memos source](https://github.com/usememos/memos)
- [Documentation](https://usememos.com/docs)
- [API reference](https://usememos.com/docs/api/latest)
- [MCP integration](https://usememos.com/docs/integrations/mcp)
- [Upstream releases](https://github.com/usememos/memos/releases)
- [Discord](https://discord.gg/tfPJa4UmAv)

### Why the name march-memos?

The name works from **march** as a month, a setting out, and steady progress: begin with one thought, then keep adding to the record.

## License

march-memos is open source under the [MIT License](LICENSE).
