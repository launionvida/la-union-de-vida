# VPN Controller Demo

Este proyecto ya tiene un controlador VPN funcional con API REST y generación de configuraciones WireGuard por nodo.

## Componentes clave

- [internal/server/server.go](internal/server/server.go): lógica del controlador, usuarios, auth keys, nodos y generación de peers.
- [internal/server/api.go](internal/server/api.go): endpoints REST para usuarios, auth keys, nodos y WG config.
- [cmd/vpnserver/main.go](cmd/vpnserver/main.go): servidor HTTP principal.
- [scripts/demo-vpn.ps1](scripts/demo-vpn.ps1): demo básico de 2 nodos.
- [scripts/demo-vpn-mesh.ps1](scripts/demo-vpn-mesh.ps1): demo mesh con 3 nodos.

## Arranque

```powershell
cd D:\proyectos\vpn
go build .\cmd\vpnserver
.\vpnserver.exe
```

## Demo rápida

```powershell
cd D:\proyectos\vpn
powershell -ExecutionPolicy Bypass -File .\scripts\demo-vpn.ps1 -Clean
```

## Demo mesh

```powershell
cd D:\proyectos\vpn
powershell -ExecutionPolicy Bypass -File .\scripts\demo-vpn-mesh.ps1 -Clean
```

## Archivos generados

Las configuraciones de ejemplo se guardan bajo:

- [demo](demo)
- [demo/mesh](demo/mesh)

## Endpoint REST

### Usuarios

```powershell
Invoke-RestMethod -Method GET -Uri "http://127.0.0.1:8080/api/users"
Invoke-RestMethod -Method POST -Uri "http://127.0.0.1:8080/api/users" -ContentType "application/json" -Body '{"name":"ops"}'
```

### Auth keys

```powershell
Invoke-RestMethod -Method POST -Uri "http://127.0.0.1:8080/api/authkeys" -ContentType "application/json" -Body '{"user":"ops"}'
```

### Registro de nodo

```powershell
Invoke-RestMethod -Method POST -Uri "http://127.0.0.1:8080/api/nodes/register" -ContentType "application/json" -Body '{"auth_key":"KEY","node_id":"node-alpha","public_key":"pub-alpha","name":"office-laptop","machine_type":"linux","allowed_ips":["10.0.0.2/32"]}'
```

### Config WG por nodo

```powershell
Invoke-RestMethod -Method GET -Uri "http://127.0.0.1:8080/api/nodes/node-alpha/wg"
```

## Nota

Esto es un prototipo funcional para aprendizaje y demostración. No sustituye un despliegue real de WireGuard con gestión de interfaces, NAT, ACLs y persistencia de producción.
