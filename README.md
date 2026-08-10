dd .

# SENA IAM - Gestion de identidad y acceso

Aplicacion web para administrar usuarios, roles, permisos, sesiones activas y auditoria de inicio de sesion para una plataforma SENA.

El proyecto incluye un frontend estatico, una API REST en Go, PostgreSQL y migraciones de base de datos con Liquibase.

## Caracteristicas

- Inicio, cierre y renovacion de sesion mediante JWT.
- Recuperacion y restablecimiento de contrasena.
- Gestion de usuarios: consulta, creacion, edicion y desactivacion.
- Asignacion y revocacion de roles.
- Permisos por funcionalidad y excepciones de alcance.
- Consulta y revocacion de sesiones activas.
- Catalogo de modulos, roles y permisos RBAC.
- Auditoria de intentos de autenticacion.
- Interfaz responsive conectada a la API mediante proxy de Nginx.

## Arquitectura

```text
Navegador
  |
  | http://localhost:3000
  v
iam-frontend (Nginx + HTML/CSS/JavaScript)
  |
  | /api/v1/* proxy inverso
  v
iam-backend (Go) -----> PostgreSQL
                         ^
                         |
                      Liquibase
```

## Servicios

| Servicio      | Tecnologia                  | Puerto local | Proposito                                              |
| ------------- | --------------------------- | -----------: | ------------------------------------------------------ |
| iam-frontend  | Nginx + HTML/CSS/JavaScript |         3000 | Interfaz web y proxy hacia la API.                     |
| iam-backend   | Go                          |         8080 | API REST, autenticacion y reglas IAM.                  |
| postgres      | PostgreSQL                  |         5436 | Persistencia de usuarios, roles, sesiones y auditoria. |
| liquibase-iam | Liquibase                   |            - | Ejecuta migraciones y datos iniciales.                 |

## Requisitos

- Docker Desktop con Docker Compose v2.
- Puertos `3000`, `8080` y `5436` disponibles.

No necesitas instalar Go, PostgreSQL ni Liquibase para ejecutar el proyecto con Docker.

## Ejecucion rapida

Desde la raiz del repositorio:

```powershell
cd C:\Users\johan\Documentos\Service-Iam
docker compose up --build -d
```

Cuando los servicios esten listos, abre:

- Aplicacion: `http://localhost:3000`
- Estado de la API: `http://localhost:8080/health`

Comprueba los contenedores con:

```powershell
docker compose ps
```

El contenedor `liquibase-iam` puede aparecer como finalizado despues de aplicar las migraciones. Ese comportamiento es normal.

## Credenciales de demostracion

| Campo      | Valor                 |
| ---------- | --------------------- |
| Correo     | `admin@sena.edu.co` |
| Contrasena | `Admin123!`         |

Estas credenciales son solo para desarrollo local.

## API

La API se expone bajo `/api/v1`. Las rutas protegidas requieren:

```http
Authorization: Bearer <access_token>
```

| Metodo    | Ruta                                                 | Descripcion                          |
| --------- | ---------------------------------------------------- | ------------------------------------ |
| GET       | `/health`                                          | Estado del servicio.                 |
| POST      | `/api/v1/auth/login`                               | Inicia sesion y devuelve tokens.     |
| POST      | `/api/v1/auth/refresh`                             | Renueva el token de acceso.          |
| POST      | `/api/v1/auth/logout`                              | Cierra la sesion.                    |
| GET       | `/api/v1/auth/me`                                  | Perfil del usuario autenticado.      |
| POST      | `/api/v1/auth/password-reset/request`              | Solicita recuperacion de contrasena. |
| POST      | `/api/v1/auth/password-reset/confirm`              | Confirma una nueva contrasena.       |
| GET, POST | `/api/v1/users`                                    | Lista o crea usuarios.               |
| GET, PUT  | `/api/v1/users/{id}`                               | Consulta o actualiza un usuario.     |
| POST      | `/api/v1/users/{id}/deactivate`                    | Desactiva un usuario.                |
| GET       | `/api/v1/users/{id}/sessions`                      | Lista sesiones del usuario.          |
| DELETE    | `/api/v1/users/{id}/sessions/{session_id}`         | Revoca una sesion.                   |
| POST      | `/api/v1/users/{id}/roles`                         | Asigna un rol.                       |
| DELETE    | `/api/v1/users/{id}/roles/{role_name}`             | Revoca un rol.                       |
| GET, POST | `/api/v1/users/{id}/scope-overrides`               | Consulta o crea overrides.           |
| DELETE    | `/api/v1/users/{id}/scope-overrides/{override_id}` | Elimina un override.                 |
| GET       | `/api/v1/roles`                                    | Lista roles.                         |
| GET       | `/api/v1/modules`                                  | Lista modulos y funcionalidades.     |
| GET       | `/api/v1/reports/login-audit`                      | Consulta auditoria de autenticacion. |

Ejemplo de login:

```powershell
$body = @{ email = 'admin@sena.edu.co'; password = 'Admin123!' } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/v1/auth/login -ContentType 'application/json' -Body $body
```

## Estructura del proyecto

```text
Service-Iam/
|-- iam-backend/                  # API Go
|   |-- main.go                   # Punto de entrada y rutas HTTP
|   |-- internal/application/     # Casos de uso
|   |-- internal/config/          # Variables de entorno
|   |-- internal/domain/          # Modelos de dominio
|   |-- internal/infrastructure/  # PostgreSQL y seguridad
|   `-- internal/interfaces/http/ # Handlers y middleware
|-- iam-frontend/                 # Cliente web estatico
|   |-- index.html
|   |-- nginx.conf
|   `-- src/
|       |-- css/styles.css
|       `-- js/app.js
|-- design-software-iam-db/       # Migraciones Liquibase
|-- docker-compose.yml
`-- README.md
```

## Operacion local

Detener servicios sin borrar datos:

```powershell
docker compose down
```

Ver registros:

```powershell
docker compose logs -f
```

Reconstruir solo el frontend:

```powershell
docker compose up --build -d iam-frontend
```

Eliminar tambien la base de datos local:

```powershell
docker compose down -v
```

Abre para mirar el frontend del microservicio Iam:

```powershell
http://localhost:3000
```

## Seguridad antes de desplegar

- Cambia `ADMIN_PASSWORD`, `JWT_SECRET` y cualquier credencial de demostracion.
- Restringe CORS a los dominios reales.
- No expongas PostgreSQL publicamente si no es necesario.
- Usa HTTPS mediante proxy inverso o balanceador.
- Revisa secretos y variables de entorno antes de publicar el proyecto.

Link del video: https://youtu.be/oW_Y0E1v3gc
