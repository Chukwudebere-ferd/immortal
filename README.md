# Immortal

**Real-time developer monitoring platform** — monitor websites and API endpoints, detect downtime and slow responses, and get alerted before your users do.

> **Status: Concept / early planning.** This repository currently contains the project
> specification only. No code, demo, or release is available yet — see
> [Roadmap](#roadmap) for what is planned and in what order.

Inspired by tools such as Better Stack and UptimeRobot, Immortal aims to provide the
core of that experience — reliable health checks, clear incident history, timely
alerts, and public status pages — in a smaller, focused product built for developers.

## Problem

Teams rely on websites and APIs being up and responsive, yet often learn about
outages from users instead of their own tooling. Effective monitoring needs to be:

- **Continuous** — endpoints checked on a schedule, not just when someone looks.
- **Fast to act on** — downtime and latency regressions surfaced immediately.
- **Trustworthy** — incidents recorded with uptime history others can verify.
- **Shareable** — a public status page communicating state to users and stakeholders.

Immortal is being designed around those four needs.

## Planned capabilities

Nothing below is implemented yet; this is the intended scope, in planned order.

### Monitoring
- Scheduled health checks for websites and API endpoints
- Detection of downtime and slow responses
- API response-time tracking over time

### Incidents and uptime
- Uptime percentages per monitor
- Incident history (when checks failed, how long, and what recovered)

### Alerting
- Notifications on downtime and recovery — planned channels: email first,
  then Telegram and WhatsApp

### Status pages and real-time view
- Public status pages per service
- Live dashboard updates (planned via WebSockets or Server-Sent Events)

## Planned architecture

Conceptual only — the implementation stack is not finalised. The design centres on
decoupled background work so checks stay reliable under load:

```text
Scheduler ──► Redis queue ──► Background workers ──► Website / API endpoint
                                  │
                                  ├─► Record result (uptime, latency, incidents)
                                  ├─► Alert dispatchers (email / Telegram / WhatsApp)
                                  └─► Real-time updates (WebSockets / SSE) ──► Dashboard
```

Key engineering challenges to solve:

- **Scheduled health checks** that run reliably and on time at scale
- **Redis-backed queues** so checks are decoupled, retried, and rate-limited safely
- **Background workers** that perform checks without blocking the API or UI
- **Real-time updates** with WebSockets or SSE to push results to dashboards
- **Distributed monitoring** — checking from multiple points to reduce false
  positives caused by a single vantage point

## Roadmap

No dates are committed; phases are indicative.

1. **MVP** — first working monitors, scheduled checks, response-time tracking,
   incident history, and email alerts
2. **Alerting and status pages** — Telegram and WhatsApp alerts, public status pages
3. **Real-time dashboard** — WebSockets/SSE live updates
4. **Distributed checks** — multiple check locations to confirm incidents before alerting

## Getting started

Not yet available. The first code scaffold is the next milestone; setup and usage
instructions will be documented here once there is something to run. (No install
commands are given now, because none exist yet.)

## Contributing

Feedback and ideas are welcome via GitHub Issues. Please open an issue before
starting substantial work so proposed changes can be discussed first.

## License

No license has been selected yet. A license will be added before the first public
release; until then, no rights are granted to reuse this material.

## Author

Built and maintained by [Chukwudebere-ferd](https://github.com/Chukwudebere-ferd)
([elzipo.dev](https://github.com/Chukwudebere-ferd)). Part of a portfolio of
software projects — see the GitHub profile for more.
