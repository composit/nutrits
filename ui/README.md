# Nutrits Frontend

A Vue.js frontend for the Nutrits nutrition tracking application. Built with Vue 3, Vite, and modern JavaScript features.

## Features

- 🔐 **User Authentication**: Secure login with JWT tokens
- 🥗 **Meal Analysis Form**: Simple textarea for describing meals
- 🤖 **AI-Powered Analysis**: Uses AWS Bedrock AI for nutritional analysis
- 📊 **Nutrition Display**: Shows calories, macros, and micronutrients
- 📚 **Meal History**: View previously analyzed meals
- 💬 **Meal Chat**: AI-powered insights and questions about your meal history
- 📈 **Weekly Dashboard**: Summary of weekly nutrition trends
- 📱 **Responsive Design**: Works on desktop and mobile devices
- ⚡ **Fast Loading**: Optimized build with Vite

## Development

### Prerequisites

- Node.js 18+ and npm
- AWS CLI configured (for deployment)
- Terraform infrastructure deployed

### Setup

1. Install dependencies:
```bash
npm install
```

2. Create environment file:
```bash
cp .env.example .env
```

3. Update `.env` with your API URL:
```bash
VITE_API_URL=https://your-api-gateway-url.amazonaws.com/prod
```

4. Start development server:
```bash
npm run dev
```

The app will be available at `http://localhost:5173`

### Available Scripts

- `npm run dev` - Start development server
- `npm run build` - Build for production
- `npm run preview` - Preview production build locally
- `npm run lint` - Run ESLint

## Deployment

### Automatic Deployment

Use the provided deployment script:

```bash
./deploy.sh
```

This script will:
1. Get deployment info from Terraform outputs
2. Build the application
3. Upload to S3
4. Create CloudFront invalidation
5. Show deployment summary

### Manual Deployment

1. Build the application:
```bash
npm run build
```

2. Upload to S3:
```bash
aws s3 sync dist/ s3://your-bucket-name --delete
```

3. Create CloudFront invalidation:
```bash
aws cloudfront create-invalidation --distribution-id YOUR_DISTRIBUTION_ID --paths "/*"
```

## Architecture

### Components

- **App.vue**: Main application component with routing and auth state management
- **LoginForm.vue**: User authentication interface
- **MealForm.vue**: Meal description form and analysis display
- **MealHistory.vue**: Historical meal analysis display
- **MealHistoryChat.vue**: AI-powered chat interface for meal insights
- **WeeklyDashboard.vue**: Weekly nutrition summary and visualizations

### Services

- **api.js**: Axios-based API client with error handling and interceptors

### Environment Variables

- `VITE_API_URL`: Backend API URL (required)

## API Integration

The frontend communicates with the backend Lambda function through API Gateway:

- `POST /register` - User registration (currently disabled)
- `POST /login` - User authentication
- `POST /analyze-meal` - Analyze meal nutrition (requires auth)
- `GET /meals` - Get meal history (requires auth)
- `POST /chat-meals` - Chat with meal history (requires auth)

## Styling

The application uses:
- CSS3 with modern features (Grid, Flexbox, backdrop-filter)
- Responsive design with mobile-first approach
- Gradient backgrounds and glass-morphism effects
- Smooth animations and transitions

## Build Optimization

- Tree shaking for unused code elimination
- Asset optimization and compression
- CDN-friendly cache headers
- Minification with Terser

## Browser Support

- Chrome/Edge 88+
- Firefox 85+
- Safari 14+
- Mobile browsers (iOS Safari, Chrome Mobile)

## Infrastructure

Hosted on AWS with:
- **S3**: Static file hosting
- **CloudFront**: Global CDN with caching
- **Route 53**: DNS (optional)
- **Certificate Manager**: SSL certificates (optional)

## Security

- HTTPS everywhere via CloudFront
- S3 bucket with restricted public access
- Origin Access Control for CloudFront-S3 communication
- Environment variable validation
- Input sanitization and validation