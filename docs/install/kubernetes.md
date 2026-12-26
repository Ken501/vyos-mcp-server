# Install on Kubernetes with Helm

One shared server for your team. It needs no access to the Kubernetes API, and its pod meets
the `restricted` Pod Security Standard.

## 1. Create the Secrets

The chart uses Secrets that you create, so no credential ends up in your values:

```bash
kubectl create namespace vyos-mcp

kubectl -n vyos-mcp create secret generic vyos --from-literal=apiKey='<key>'

kubectl -n vyos-mcp create secret generic vyos-mcp-access \
  --from-literal=token="$(openssl rand -hex 32)"
```

The first holds the [router's API key](../setup.md). The second is the access token that AI
clients must send.

## 2. Install the chart

```bash
helm install vyos-mcp oci://ghcr.io/ken501/charts/vyos-mcp-server \
  --namespace vyos-mcp \
  --set vyos.url=https://vyos.example.com \
  --set vyos.existingSecret=vyos \
  --set vyos.certSHA256='<fingerprint>' \
  --set auth.existingSecret=vyos-mcp-access \
  --set mode=read-only
```

## 3. Reach it

From your computer, for a quick try:

```bash
kubectl -n vyos-mcp port-forward svc/vyos-mcp-vyos-mcp-server 8000:8000
```

and connect to `http://127.0.0.1:8000/mcp`. For lasting access, turn on the Ingress:

```yaml
ingress:
  enabled: true
  className: nginx
  host: mcp.example.com
  tls:
    secretName: mcp-example-com-tls
```

Clients then connect to `https://mcp.example.com/mcp`. Read the access token with:

```bash
kubectl -n vyos-mcp get secret vyos-mcp-access -o jsonpath='{.data.token}' | base64 -d
```

## Values

| Value | Default | Meaning |
| --- | --- | --- |
| `mode` | `read-only` | [What the server may do](../configuration.md#modes) |
| `logLevel` | `info` | `debug`, `info`, `warn` or `error` |
| `vyos.url` | | URL of the router's API. Required |
| `vyos.existingSecret` | | Secret with the API key in `apiKey`. Required |
| `vyos.certSHA256` | | [Fingerprint](../setup.md#3-get-the-certificates-fingerprint) of the router's certificate |
| `vyos.caConfigMap` | | Instead: ConfigMap with the CA in `ca.crt` |
| `vyos.insecureSkipVerify` | `false` | Don't check the router's certificate |
| `auth.existingSecret` | | Secret with the access token in `token`, at least 32 characters. Required |
| `replicaCount` | `1` | The server keeps no state, so any number works |
| `image.repository`, `.tag`, `.pullPolicy` | the release's image | |
| `service.type`, `.port`, `.annotations` | `ClusterIP`, `8000` | |
| `ingress.enabled`, `.className`, `.annotations`, `.host` | `false` | |
| `ingress.tls.enabled`, `.secretName` | `true` | An empty name uses the controller's default certificate |
| `podSecurityContext`, `securityContext` | restricted, UID 65532 | Set the IDs to `null` on OpenShift |
| `resources` | 10m CPU, 32Mi to 256Mi memory | |
| `imagePullSecrets`, `podAnnotations`, `podLabels`, `priorityClassName`, `nodeSelector`, `tolerations`, `affinity`, `nameOverride`, `fullnameOverride` | empty | |

The server reads the Secrets when it starts. After changing one, restart it:
`kubectl -n vyos-mcp rollout restart deployment`.

## With Argo CD

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: vyos-mcp
  namespace: argocd
spec:
  project: default
  source:
    repoURL: ghcr.io/ken501/charts
    chart: vyos-mcp-server
    targetRevision: 0.1.0
    helm:
      valuesObject:
        vyos:
          url: https://vyos.example.com
          existingSecret: vyos
          certSHA256: <fingerprint>
        auth:
          existingSecret: vyos-mcp-access
  destination:
    server: https://kubernetes.default.svc
    namespace: vyos-mcp
```

## Next

[Connect your client](../clients.md#a-shared-server). For later: [how to update](update.md).
