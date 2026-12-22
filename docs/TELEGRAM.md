# Telegram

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

The bot gives itself a picture, a description and a menu the first time it starts, once. What you
change in @BotFather afterwards stays. One picture can only be set by hand: the one above
"What can this bot do?" in an empty chat. In @BotFather, send `/mybots`, choose the bot, then
**Edit Bot** and **Edit Description Picture**, and upload
[description.png](./brand/telegram/description.png).

## Connect a chat

1. Open **Alerts** and choose **Connect Telegram**.
2. Choose **Open the bot** and press **Start**.
3. Add the bot to your channel or group with the buttons it offers, or choose **Send everything here**
   for a direct chat. In a channel it must be an admin that can post.

The bot says so in the chat once it is connected, then posts a first status report.

**Already added the bot?** Post the one-time code from **Connect Telegram** in that chat. In a
group, send `/start` followed by the code. A code is valid for 15 minutes and works once.

If the bot is added to a chat that is not connected, it posts what to do next. Send `/status` in a
connected chat for a report at any time.

The code proves that whoever connects the chat has access to your Pulse. The bot reads the messages
Telegram delivers to it, answers only the ones described here, and stores none of them.

## Buttons

- Under an alert, **Right now** shows how that server is doing, only to whoever pressed it.
- Under a status report, **Refresh** updates the same message.
- In a private chat, `/menu` has status, alerts, routines and help.

Every press checks again what the chat may see. Links to Pulse need `PULSE_PUBLIC_URL`
to be a public address.

## Run routines from the bot

Owners and admins can link their own Telegram account and run saved commands, such
as a redeploy, from a private chat with the bot. See [ROUTINES.md](./ROUTINES.md).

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
