# Telegram alerts

Pulse can post alerts, recoveries and scheduled status reports to a Telegram
channel, group or direct chat.

## Set up the bot (once per Pulse server)

1. In Telegram, message [@BotFather](https://t.me/BotFather), send `/newbot`, and
   copy the token it gives you.
2. Add it to `.env` on the machine that runs the Pulse API:

   ```bash
   TELEGRAM_BOT_TOKEN=<token from BotFather>
   ```

3. Restart the API (`./deploy.sh`, or `docker compose up -d`).

The token is a secret. Never commit it. If it leaks, send `/revoke` to @BotFather,
then put the new token in `.env`. Connected chats keep working with the new token.

## Connect a chat

1. Open **Alerts** and choose **Connect Telegram**.
2. Add the bot to your chat. In a channel it must be an admin that can post.
3. Post the one-time code there. It is valid for 15 minutes and can be used once.

The code proves that whoever connects the chat can post in it. Pulse only reads the
bot's messages while a code is waiting.

## What is sent

| Setting | Effect |
|---|---|
| Send alerts | A message when a rule starts firing |
| Say when it recovers | A follow-up when it clears |
| Which alerts | Everything, warning and up, or critical only |
| Status report | Every 1, 6, 12 or 24 hours, at the time you choose |

Rules are evaluated on the server about every 15 seconds, whether or not a dashboard
is open.

## Troubleshooting

- **"Not delivering"**: the card shows Telegram's reason. Usually the bot was removed
  from the chat or lost permission to post.
- **The code is never picked up**: only one program can read a bot's messages. Remove
  any webhook, and do not share one bot between two Pulse servers.
- **Telegram is blocked where the API runs**: point `TELEGRAM_API_URL` at a
  [self-hosted Bot API server](https://github.com/tdlib/telegram-bot-api).
