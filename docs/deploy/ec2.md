# Deploy to your EC2 server

The pipeline (`.github/workflows/pipeline.yml`) builds the Memos image on GitHub, publishes it to GHCR, and
deploys it to each team member's EC2 server. The deploy job runs on a self-hosted GitHub Actions runner
installed on that server, so GitHub needs no SSH key or AWS credentials.

Each team member does steps 1–4 once, for their own server.

## 1. Launch the server

In AWS Academy, start **Learner Lab** and open the console in **US East (N. Virginia)**. Open
**EC2 → Instances → Launch instances**.

| Setting | Value |
| --- | --- |
| Name | `memos-<your name>` |
| Image | Ubuntu Server 24.04 LTS, 64-bit (x86) |
| Instance type | `t3.micro` |
| Key pair | Create one as **RSA**, **.pem**, and keep the file outside the repository |
| Network | Default VPC and subnet, **Auto-assign public IP** enabled |
| Storage | 16 GiB gp3 |

Security group inbound rules:

| Type | Port | Source | Why |
| --- | --- | --- | --- |
| SSH | 22 | **My IP** | You set the server up over SSH |
| HTTP | 80 | **Anywhere (0.0.0.0/0)** | The deployment must be publicly accessible |

When the instance is **Running**, copy its **Public IPv4 address**. To keep the address when the lab
restarts the server, allocate an **Elastic IP** (**EC2 → Elastic IPs → Allocate**) and associate it with
the instance, if your Learner Lab allows it.

If you reuse the server from the week 10 lab, stop the app that still uses port 80 first:
`cd ~/mern-deploy && sudo docker compose -f compose.deploy.yaml down`.

## 2. Install Docker

Connect from Git Bash with the command under **Connect → SSH client**, for example
`ssh -i "/c/Users/YOU/.ssh/memos.pem" ubuntu@YOUR_PUBLIC_DNS`. Then, on the server:

```bash
sudo apt update
sudo apt install -y ca-certificates curl
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
sudo tee /etc/apt/sources.list.d/docker.sources >/dev/null <<'EOF'
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: noble
Components: stable
Architectures: amd64
Signed-By: /etc/apt/keyrings/docker.asc
EOF
sudo apt update
sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo systemctl enable --now docker
sudo -n docker compose version
```

## 3. Register the runner

Registering a runner needs admin access to the repository. A teammate without it asks the owner for a
registration token, or for admin access.

1. In the repository, open **Settings → Actions → Runners → New self-hosted runner**, and pick **Linux**,
   **x64**.
2. On the server, run the commands GitHub shows, in a new folder such as `~/memos-runner`. Rename only the
   folder: the download and checksum lines must stay exactly as GitHub shows them. When asked for labels,
   enter your own label: `ec2-<your name>`, for example `ec2-serena`. Skip `./run.sh`.
3. From that folder, install the runner as a service so it survives restarts:

   ```bash
   sudo ./svc.sh install ubuntu
   sudo ./svc.sh start
   ```

**Checkpoint:** the runner shows as **Idle** in **Settings → Actions → Runners** with your label.

## 4. Add your label to the pipeline

Open **Settings → Secrets and variables → Actions → Variables** and edit `DEPLOY_RUNNERS` (create it the
first time). It is a JSON list of every team member's label:

```json
["ec2-serena", "ec2-rohina"]
```

The deploy stage runs once for each label. List only runners that are registered: a deploy job for a missing
runner waits for it.

## 5. Deploy

Push to `main`, or run **Actions → Pipeline → Run workflow** on `main`. When **Deploy (ec2-your-name)** passes,
open `http://YOUR_PUBLIC_IPV4`. Create the first account there: on a fresh instance it becomes the admin.

Record your URL and the link to that run in [`Team.md`](../../Team.md).

The database lives in the `memos-data` Docker volume on the server, so redeploys keep every account and memo.

## Troubleshooting

- **Cannot connect to the Docker daemon:** run `sudo systemctl status docker --no-pager`. If it failed with
  `no sockets found via socket activation`, which happens when Docker's packages replace Ubuntu's `docker.io`,
  run `sudo systemctl reset-failed docker.socket docker.service`, `sudo systemctl enable --now docker.socket`
  and `sudo systemctl start docker.service`, then re-run the failed deploy job.
- **Deploy is queued:** the server is stopped or the runner is offline. Start the instance, then on the
  server run `cd ~/memos-runner && sudo ./svc.sh status`, and `sudo ./svc.sh start` if it is stopped.
- **The site does not load:** on the server, `curl -fsS http://127.0.0.1/healthz` should print `Service ready.`
  If it does, check the HTTP rule and that you use the current public address.
- **After the lab restarts the server:** the container restarts with Docker. Without an Elastic IP the public
  address changes; update `Team.md`.
- **Logs:** `cd ~/memos-deploy && sudo docker compose -f compose.deploy.yaml logs --tail 100`.
