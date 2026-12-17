# AGENTS.md

## Public Repository

This repository is public. Everything written to commit messages, PR titles and descriptions, issues, comments, code comments, and test fixtures is visible to the public and remains in Git/GitHub edit history.

Before writing or posting anything — even when summarizing context pasted by the user — scrub all private or employer-internal details:

- **No internal identifiers:** no internal service, app, repo, cluster, namespace, pod, shard, hostname, or resource names, and no deployed dependency versions of internal services.
- **No production operational data:** no fleet sizing, worker counts, request/error rates, production configs, raw logs, stack traces, or incident timelines, timestamps, durations, and IDs.
- **No internal links or tool names:** no URLs or names for internal dashboards, chat threads, issue trackers, docs, or internal AI/automation tools.
- **No sensitive data:** no customer, user, or merchant data, PII, tokens, or secrets.

Rewrite any real-world motivation or reproduction in generic, self-contained terms (e.g., "multi-threaded server", "cache failover", synthetic identifiers). If the user supplies internal context and asks you to draft a PR or issue, rewrite it generically rather than quoting it verbatim, and flag anything that still looks internal before posting.
