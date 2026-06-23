# WeCom (企业微信) Configuration Guide

## Prerequisites

1. A WeCom enterprise account (企业微信)
2. Admin access to the WeCom management console

## Step 1: Create an Application

1. Log in to [WeCom Admin Console](https://work.weixin.qq.com/)
2. Go to **应用管理** (Application Management)
3. Create a new application or select an existing one
4. Note down the following values:
   - **AgentId**: The application ID
   - **Secret**: The application secret (click to reveal)

## Step 2: Get Corporation ID

1. In the admin console, go to **我的企业** (My Enterprise)
2. Find the **企业ID** (Corporation ID) at the top
3. Copy this value

## Step 3: Configure Callback (Optional)

For receiving callbacks (approval notifications, contact changes, etc.):

1. In your application settings, find **企业微信授权回调** or **设置API接收**
2. Set the callback URL: `https://your-domain.com/api/wecom/callback`
3. Configure:
   - **Token**: A custom string you choose (e.g., `dgtwecom2024`)
   - **EncodingAESKey**: Click "随机获取" to generate

## Step 4: Update Environment Variables

Edit `/backend/.env`:

```env
WECOM_CORP_ID=your_corp_id_here
WECOM_AGENT_ID=1000002
WECOM_SECRET=your_app_secret_here
WECOM_TOKEN=your_token_here
WECOM_ENCODING_AES_KEY=your_encoding_aes_key_here
```

## Step 5: Configure Login

### QR Code Login
The QR login URL format is:
```
https://open.work.weixin.qq.com/wwopen/sso/qrConnect?appid=CORP_ID&agentid=AGENT_ID&redirect_uri=REDIRECT_URI&state=STATE
```

### OAuth Web Login
For web OAuth, configure the redirect URI in WeCom admin console under **网页授权及JS-SDK**.

## API Endpoints

Once configured, the following endpoints are available:

### Authentication
- `POST /api/auth/login` - Login with WeCom code
- `GET /api/auth/wecom/qr-url` - Get QR login URL

### Approvals
- `GET /api/wecom/approvals` - List approvals
- `POST /api/wecom/approvals` - Initiate approval
- `GET /api/wecom/approvals/:id` - Get approval details
- `PUT /api/wecom/approvals/:id/cancel` - Cancel approval

### Calendar
- `GET /api/wecom/calendar/events` - List events
- `POST /api/wecom/calendar/events` - Create event
- `PUT /api/wecom/calendar/events/:id` - Update event

### Notifications
- `POST /api/wecom/notifications` - Send notification

### Organization Sync
- `POST /api/wecom/sync/departments` - Sync departments
- `POST /api/wecom/sync/employees` - Sync employees
- `POST /api/wecom/sync/full` - Full sync

## Development Mode

When `APP_ENV=development`:
- Mock login is enabled (no WeCom required)
- Use "Mock Login" button on login page
- Mock token is accepted by the backend

## Testing

1. Start the backend: `go run cmd/server/main.go`
2. Start the frontend
3. Use Mock Login for development
4. For production testing, configure WeCom and use QR/OAuth login
