# ZetTrack API Documentation

Base URL: Configured via `AppPort` in service config

## Authentication

Most endpoints require authentication using a JWT bearer token. Include the token in the `Authorization` header:

```
Authorization: Bearer <token>
```

---

## Endpoints

### Health Check

**GET** `/api/status`

Check if the server is running.

**Authentication:** Not required

**Response:**
- **200 OK**
  ```
  OK
  ```

---

### Authentication Request

**POST** `/api/auth/request`

Request an authentication token. Sends an email with a JWT bearer token to the provided email address.

**Authentication:** Not required

**Request Body:**
```json
{
  "email": "user@example.com"
}
```

**Response:**
- **200 OK**
  ```json
  {
    "status": "Sent"
  }
  ```
- **400 Bad Request** - Invalid JSON or email format
- **500 Internal Server Error** - Failed to send email

---

### Refresh Authentication

**GET** `/api/auth/refresh`

Refresh the JWT token for the authenticated user.

**Authentication:** Required

**Response:**
- **200 OK**
  ```json
  {
    "bearer": "eyJhbGciOiJIUzI1NiIs..."
  }
  ```
- **401 Unauthorized** - Invalid or missing bearer token
- **500 Internal Server Error** - Failed to generate token

---

### Execute

**POST** `/api/execute`

Extract content from a URL and process it with an AI prompt.

**Authentication:** Required

**Rate Limiting:** 
- Non-premium users: 4 requests per hour
- Premium users: Unlimited

**Request Body:**
```json
{
  "url": "https://example.com",
  "prompt": "Summarize this article"
}
```

**Validation:**
- `url`: Required, non-empty string
- `prompt`: Required, minimum 5 characters

**Response:**
- **200 OK**
  ```json
  {
    "status": "Success",
    "body": "AI-generated response based on the prompt..."
  }
  ```
  or
  ```json
  {
    "status": "Failed",
    "body": ""
  }
  ```
- **400 Bad Request** - Invalid JSON, missing url, or invalid prompt
- **401 Unauthorized** - Invalid or missing bearer token
- **429 Too Many Requests** - Rate limit exceeded (non-premium users only)
- **502 Bad Gateway** - Failed to extract content or process prompt

---

### Create Subscription

**POST** `/api/subscriptions`

Create a new subscription to periodically execute a prompt on a URL.

**Authentication:** Required

**Request Body:**
```json
{
  "url": "https://example.com",
  "prompt": "Summarize this article",
  "timezone": "America/New_York",
  "frequency": "Daily"
}
```

**Validation:**
- `url`: Required, must be a valid HTTP/HTTPS URL
- `prompt`: Required, minimum 5 characters
- `timezone`: Required, must be a valid IANA timezone
- `frequency`: Required, one of: `Hourly`, `Daily`, `Weekly`, `Monthly`
  - **Note:** `Hourly` frequency is only available for premium users

**Response:**
- **200 OK**
  ```json
  {
    "id": "abc123",
    "url": "https://example.com",
    "email": "user@example.com",
    "prompt": "Summarize this article",
    "timezone": "America/New_York",
    "frequency": "Daily",
    "nextRunAt": "2026-04-17T10:00:00Z",
    "lastRunAt": null
  }
  ```
- **400 Bad Request** - Invalid JSON or validation error
- **401 Unauthorized** - Invalid or missing bearer token
- **403 Forbidden** - Hourly frequency requested by non-premium user
- **500 Internal Server Error** - Failed to create subscription

---

### Get All Subscriptions

**GET** `/api/subscriptions`

Retrieve all subscriptions for the authenticated user.

**Authentication:** Required

**Response:**
- **200 OK**
  ```json
  [
    {
      "id": "abc123",
      "url": "https://example.com",
      "email": "user@example.com",
      "prompt": "Summarize this article",
      "timezone": "America/New_York",
      "frequency": "Daily",
      "nextRunAt": "2026-04-17T10:00:00Z",
      "lastRunAt": "2026-04-16T10:00:00Z"
    }
  ]
  ```
- **401 Unauthorized** - Invalid or missing bearer token
- **500 Internal Server Error** - Failed to retrieve subscriptions

---

### Update Subscription

**PUT** `/api/subscriptions/{id}`

Update an existing subscription. Users can only update their own subscriptions.

**Authentication:** Required

**URL Parameters:**
- `id`: Subscription ID

**Request Body:**
```json
{
  "url": "https://example.com/updated",
  "prompt": "Updated prompt",
  "timezone": "America/Los_Angeles",
  "frequency": "Weekly"
}
```

**Validation:**
- Same validation rules as Create Subscription
- User must be the owner of the subscription

**Response:**
- **200 OK**
  ```json
  {
    "id": "abc123",
    "url": "https://example.com/updated",
    "email": "user@example.com",
    "prompt": "Updated prompt",
    "timezone": "America/Los_Angeles",
    "frequency": "Weekly",
    "nextRunAt": "2026-04-23T10:00:00Z",
    "lastRunAt": "2026-04-16T10:00:00Z"
  }
  ```
- **400 Bad Request** - Invalid JSON, missing ID, or validation error
- **401 Unauthorized** - Invalid or missing bearer token
- **403 Forbidden** - User is not the owner or hourly frequency requested by non-premium user
- **500 Internal Server Error** - Failed to update subscription

---

### Delete Subscription

**DELETE** `/api/subscriptions/{id}`

Delete a subscription. Users can only delete their own subscriptions.

**Authentication:** Required

**URL Parameters:**
- `id`: Subscription ID

**Response:**
- **200 OK** (empty response)
- **400 Bad Request** - Missing subscription ID
- **401 Unauthorized** - Invalid or missing bearer token
- **403 Forbidden** - User is not the owner of the subscription
- **500 Internal Server Error** - Failed to delete subscription

---

## Data Models

### Subscription

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Unique subscription identifier |
| `url` | string | URL to extract content from |
| `email` | string | Owner's email address |
| `prompt` | string | AI prompt to process the content |
| `timezone` | string | IANA timezone for scheduling |
| `frequency` | string | Execution frequency: `Hourly`, `Daily`, `Weekly`, or `Monthly` |
| `nextRunAt` | timestamp | Next scheduled execution time |
| `lastRunAt` | timestamp | Last execution time (null if never executed) |

### Frequency Values

- `Hourly` - Execute every hour (premium users only)
- `Daily` - Execute once per day
- `Weekly` - Execute once per week
- `Monthly` - Execute once per month

---

## Error Response Format

All error responses use the following JSON format:

```json
{
  "error": {
    "message": "Error description"
  }
}
```

For simple errors, some endpoints may return plain text error messages.
