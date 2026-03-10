# Realtime WebSocket Protocol

## Connection
- Endpoint: `ws://localhost:8080/ws`
- Authentication:
  - Query param: `token=<access_token>`
  - Or header: `Sec-WebSocket-Protocol: token=<access_token>`
- If token invalid, server responds with HTTP 401 and JSON error.

## Server Hello
After successful connect the server sends a hello message:
```json
{
  "type": "hello",
  "user_id": "user-123",
  "server_time_unix": 1720000000,
  "reconnect_after_s": 3
}
```

## Ping/Pong
- Server sends WebSocket ping every ~25s.
- Client should respond with pong (handled automatically by most WS clients).

## Client Messages

### Call Create/Join/Leave
```json
{ "type": "call.create", "chatId": "chat-uuid" }
```
```json
{ "type": "call.join", "roomId": "room-uuid" }
```
```json
{ "type": "call.leave", "roomId": "room-uuid" }
```
```json
{ "type": "call.cancel", "roomId": "room-uuid", "chatId": "chat-uuid" }
```

### Call Signaling
```json
{
  "type": "call.offer",
  "roomId": "room-uuid",
  "toUserId": "user-uuid",
  "sdp": "{...}"
}
```
```json
{
  "type": "call.answer",
  "roomId": "room-uuid",
  "toUserId": "user-uuid",
  "sdp": "{...}"
}
```
```json
{
  "type": "call.ice",
  "roomId": "room-uuid",
  "toUserId": "user-uuid",
  "candidate": "{...}"
}
```

### Call Ended
```json
{
  "type": "call.ended",
  "roomId": "room-uuid",
  "fromUserId": "user-uuid"
}
```

### Call Canceled
```json
{
  "type": "call.canceled",
  "roomId": "room-uuid",
  "fromUserId": "user-uuid",
  "chatId": "chat-uuid"
}
```

### Call Invite
```json
{
  "type": "call.invite",
  "roomId": "room-uuid",
  "fromUserId": "user-uuid",
  "chatId": "chat-uuid"
}
```

### Call Created
```json
{
  "type": "call.created",
  "roomId": "room-uuid",
  "chatId": "chat-uuid"
}
```

### Presence Heartbeat
Send every ~10-20s to keep online status fresh (server TTL 30s):
```json
{
  "type": "presence.heartbeat"
}
```

### Typing
```json
{
  "type": "typing.start",
  "chatId": "chat-uuid"
}
```
```json
{
  "type": "typing.stop",
  "chatId": "chat-uuid"
}
```

## Server Messages

### Call Participants
```json
{
  "type": "call.participants",
  "roomId": "room-uuid",
  "participants": ["user-1", "user-2"]
}
```

### Call Signaling
```json
{
  "type": "call.offer",
  "roomId": "room-uuid",
  "fromUserId": "user-uuid",
  "toUserId": "user-uuid",
  "sdp": "{...}"
}
```
```json
{
  "type": "call.answer",
  "roomId": "room-uuid",
  "fromUserId": "user-uuid",
  "toUserId": "user-uuid",
  "sdp": "{...}"
}
```
```json
{
  "type": "call.ice",
  "roomId": "room-uuid",
  "fromUserId": "user-uuid",
  "toUserId": "user-uuid",
  "candidate": "{...}"
}
```

### Typing Fanout
```json
{
  "type": "typing.start",
  "chatId": "chat-uuid",
  "userId": "user-uuid"
}
```

### Presence Update
```json
{
  "type": "presence.update",
  "userId": "user-uuid",
  "status": "online"
}
```

### Chat Message Created
```json
{
  "type": "chat.message.created",
  "chat_id": "chat-uuid",
  "message_id": "message-uuid",
  "sender_id": "user-uuid",
  "created_at": 1720000000,
  "text": "hello",
  "kind": "text",
  "client_message_id": "client-uuid"
}
```

### Message Read
```json
{
  "type": "message.read",
  "chatId": "chat-uuid",
  "userId": "user-uuid",
  "readAt": 1720000000
}
```

## Example Client (JS)
```js
const ws = new WebSocket("ws://localhost:8080/ws?token=ACCESS_TOKEN");
ws.onmessage = (ev) => console.log("message", ev.data);
ws.onclose = () => setTimeout(() => reconnect(), 3000);
setInterval(() => ws.send(JSON.stringify({ type: "presence.heartbeat" })), 15000);
```

## Error Format
Errors use the shared gateway format:
```json
{
  "code": "unauthorized",
  "message": "invalid token",
  "trace_id": "..."
}
```
