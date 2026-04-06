# Mail Tracker GO Fiber

Mail Tracker GO Fiber is a lightweight Fiber service for sending tracked Gmail messages and reading open activity per recipient with MongoDB Atlas storage.

![Mail Tracker GO Fiber terminal](assets/mailtruck-terminal.svg)

## Stack

- Go
- Fiber
- MongoDB Atlas
- Gmail SMTP
- Charm CLI (`huh`, `lipgloss`)
- Cloudflare Tunnel or any public tunnel for quick testing

## What It Does

- Creates one tracked email per recipient so open stats stay separated
- Stores messages and events in MongoDB Atlas
- Lets you draft, send, inspect stats, simulate tracking, and load long message bodies from `.txt` files
- Works well for local testing with a public tunnel URL

## Quick Use

1. Set your values in `.env`.
2. Start the server with `go run ./cmd/server`.
3. Expose `http://localhost:3000` with Cloudflare Tunnel.
4. Put the public tunnel URL in `MAILTRUCK_BASE_URL`.
5. Run `go run ./cmd/cli`.
6. Use the terminal menu to launch the server, compose a tracked message, and inspect stats.

## Required Environment

```env
MAILTRUCK_SERVER_ADDRESS=:3000
MAILTRUCK_BASE_URL=https://your-public-tunnel.example
MONGODB_URI=mongodb+srv://username:password@your-cluster.mongodb.net/?retryWrites=true&w=majority&appName=MailTruck
MONGODB_DATABASE=mailtruck
MONGODB_COLLECTION=messages
GMAIL_SMTP_USER=your@gmail.com
GMAIL_APP_PASSWORD=your-16-character-app-password
GMAIL_FROM_NAME=MailTruck
```

## Notes

- Gmail image proxying means open counts are approximate, not guaranteed.
- If your tunnel URL changes, older emails keep the old tracking pixel URL.
- For quick external testing, Cloudflare Tunnel is a better fit than free ngrok in this project.

## Disclaimer

This tool is provided for testing, product demos, and legitimate email workflow research. The author does not accept responsibility for unethical, abusive, deceptive, or unauthorized usage.

## Copyright And Contributions

Copyright © Mohamed Amine Ammar. All rights reserved.

If you want to improve this tool, please contact the author or open a pull request. Contributions are welcome for respectful and legitimate use cases. Unauthorized reuse, redistribution, or misuse remains prohibited without the author's approval.
