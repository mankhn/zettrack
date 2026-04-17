const fs = require('fs');
const path = require('path');

const envPath = path.resolve(__dirname, '.env');
if (fs.existsSync(envPath)) {
  fs.readFileSync(envPath, 'utf-8')
    .split('\n')
    .forEach(line => {
      const trimmed = line.trim();
      if (!trimmed || trimmed.startsWith('#')) return;
      const idx = trimmed.indexOf('=');
      if (idx === -1) return;
      const key = trimmed.slice(0, idx).trim();
      const val = trimmed.slice(idx + 1).trim().replace(/^["']|["']$/g, '');
      if (key) process.env[key] = val;
    });
}

module.exports = {
  apps: [
    {
      name: 'zettrack-extractor',
      script: './bin/extractor',
      interpreter: 'none',
      env_file: '.env',
      autorestart: true,
      watch: false,
    },
    {
      name: 'zettrack-mailer',
      script: './bin/mailer',
      interpreter: 'none',
      env_file: '.env',
      autorestart: true,
      watch: false,
    },
    {
      name: 'zettrack-prompt',
      script: './bin/prompt',
      interpreter: 'none',
      env_file: '.env',
      autorestart: true,
      watch: false,
    },
    {
      name: 'zettrack-scheduler',
      script: './bin/scheduler',
      interpreter: 'none',
      env_file: '.env',
      autorestart: true,
      watch: false,
    },
    {
      name: 'zettrack-service',
      script: './bin/service',
      interpreter: 'none',
      env_file: '.env',
      autorestart: true,
      watch: false,
    },
  ],
};
