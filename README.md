# VPN Controller System

Este proyecto es una versión simplificada inspirada en la arquitectura de Tailscale y Headscale: un controlador de red privada, autenticación con claves, registro de nodos y generación de configuración de peers.

## Objetivo

- Gestionar usuarios
- Emitir claves de registro
- Registrar nodos remotos
- Generar configuración de peers para cada nodo
- Soportar el patrón base de una VPN mesh / private network

## Estructura

- `internal/server`: lógica del controlador VPN
- `cmd/vpnctl`: herramienta de consola para pruebas y uso básico
- `server_test.go`: pruebas de validación del comportamiento principal

## Ejecución

```bash
go test ./...
```

## Flujo básico

1. Crear usuario
2. Generar `auth key`
3. Registrar nodo con la clave
4. Consultar configuración del nodo
5. Compartir peers con otros nodos

## Nota

Es una implementación ligera, orientada a comprender la lógica central del sistema y servir como base para ampliarla con:

- API REST
- persistencia con SQLite/PostgreSQL
- autenticación real
- endpoints de administración
- WireGuard config generation
- control de usuarios y ACLs
