require('dotenv').config();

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
