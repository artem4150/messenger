# Web Push Notifications

## Overview
Gateway supports Web Push subscriptions and sends notifications for new chat messages when recipients are offline.

## Endpoints
- `GET /api/push/public-key` -> `{ "publicKey": "..." }`
- `POST /api/push/subscribe` -> body is a Web Push subscription JSON
- `POST /api/push/unsubscribe` -> body is a Web Push subscription JSON

## Env
- `VAPID_PUBLIC_KEY`
- `VAPID_PRIVATE_KEY`
- `VAPID_SUBJECT` (default: `mailto:admin@example.com`)

## Client
Service worker lives at `web/public/sw.js`. The web client calls `subscribeToPush()` after user gesture.
