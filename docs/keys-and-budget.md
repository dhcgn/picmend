# Keys and budget

## How PicMend stores keys

The keys are in `%APPDATA%\PicMend\config.json` as **readable text**. Everyone who can use your Windows account, every program that runs in it, and every backup of that folder can read them. PicMend never shows them again and sends them only to Replicate and OpenAI. <!-- ref:pm:operation.api-key -->

So protect the keys at the provider. If somebody gets one, the damage is then limited:

- Use **separate keys** only for PicMend.
- Set a **limit** for them, see below.
- Never put `config.json` into Git, a chat or a shared folder.
- If a key has been visible anywhere, revoke it and create a new one.

## OpenAI

1. Create a project only for PicMend and a key in it: <https://platform.openai.com/api-keys>
2. Open the limits of the project, set a monthly spend limit and turn on **Enforce a hard limit**. If your project offers it, you can also set a hard limit for the key itself.
3. A spend alert is not enough. It only sends a message.

When the limit is reached, OpenAI refuses requests and PicMend shows the message. Details: <https://developers.openai.com/api/docs/guides/spend-limits>

## Replicate

We found no monthly limit at Replicate, so the credit is the limit:

1. Create a token only for PicMend: <https://replicate.com/account/api-tokens>
2. Buy a small amount of prepaid credit.
3. Keep **auto reload off**.

New jobs stop when the credit is used up. A job that is already running can go slightly over it. Details: <https://replicate.com/docs/topics/billing/prepaid-credit>

## Limits in PicMend

PicMend has a limit per run ($2) and per month ($20). You can change both in the settings. Before each picture it adds up the real costs so far and the forecast of all running pictures, and does not start a picture that would pass a limit. <!-- ref:pm:costs.limit -->

This is only a second safety net:

- PicMend knows only its own runs, not other programs that use the same key.
- For OpenAI it calculates the cost from the reported usage with the token prices of December 2026.
- For Replicate it uses the price table in the settings. Check these prices from time to time, because Replicate can change them.
- For models without a price it cannot protect you. The forecast warns you about them.
- A picture that was stopped or refused may still be charged. PicMend counts such pictures as $0.
