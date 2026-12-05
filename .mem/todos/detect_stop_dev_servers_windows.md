---
title: Detect and stop dev servers on Windows
priority: low
created_at: "2026-12-05T14:53:08+02:00"
---

Dev-server detection (internal/servers) uses lsof and ps and finds nothing on Windows, so 🖥️ DEV SERVERS and mem servers stop do nothing there. Windows support needs listening sockets with pids (Get-NetTCPConnection or netstat -ano), the process tree (parent pids, e.g. Get-CimInstance Win32_Process), and each process's working directory, which Windows does not expose for other processes without reading their PEB, so attribution to the project may need another signal such as the executable path or command line. Stopping would use taskkill /T /PID. Only worth doing if mem is used for dev work on Windows.
