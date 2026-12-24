## 8. The web board (optional)

**Offer** the web board: the squad board, served by the server as a page, read-only, to the
user's tailnet only, to follow the squad from a phone (the Orca mobile app shows no plugin). It
needs Node.js on the server: if `NODE_MAJOR` was empty in step 3, run the bootstrap again with
`NODE_MAJOR=24` first. On a yes:

```sh
ssh -p <port> <user@host> "sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/board-web.sh install"
```

Give the address it prints. Every sync rebuilds it; `board-web.sh remove` takes it away.

