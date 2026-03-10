# Event Subjects

## NATS

### chat.message.created
Payload JSON:
```json
{
  "chat_id": "chat-uuid",
  "message_id": "message-uuid",
  "sender_id": "user-uuid",
  "created_at": 1720000000,
  "text": "hello",
  "kind": "text",
  "client_message_id": "client-uuid"
}
```

- `created_at`: unix seconds
- `text`: message text for text messages
- `kind`: `text` or `voice`
- `client_message_id`: optional client id for idempotency
- Gateway consumes this subject and broadcasts to WebSocket users who are members of the chat.
