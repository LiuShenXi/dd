export default {
  batchImageGuide: {
    title: 'Batch Image Generation',
    description: 'Submit multiple prompts in one job and download the generated images when complete'
  },
  // Home Page
  home: {
    viewDocs: 'View Documentation',
    docs: 'Docs',
    resources: {
      pricing: 'Compare plans',
      guides: 'Guides',
      faq: 'FAQ',
      updates: 'Updates',
      about: 'About us',
      updated: 'Updated {date}',
      related: 'Related pages',
      priceTable: 'Pricing and quotas',
      amount: 'Usage quota',
      cycle: 'Every {days} days',
      term: '{days} days',
      concurrency: 'Default limit',
      dualConcurrency: 'Limit per model',
      quotaNote: '¥ is the price in CNY. $ indicates the usage quota.',
      dualNote: 'Dual passes have separate quotas and concurrency limits for GPT and Gemini.',
      priceError: 'Plan prices are temporarily unavailable.',
      loadError: 'Unable to load this page.',
      adminOnly: 'Admins only',
      noPlans: 'No public plans available.',
      retry: 'Try again',
      missing: 'Page not found'
    },
    switchToLight: 'Switch to Light Mode',
    switchToDark: 'Switch to Dark Mode',
    dashboard: 'Dashboard',
    login: 'Login',
    getStarted: 'Get Started',
    goToDashboard: 'Go to Dashboard',
    activatePass: 'Get a pass',
    activatePassHint: 'Choose a monthly pass, then return with your code to activate it.',
    resets: {
      previousMonth: 'Resets last month',
      currentMonth: 'Resets this month',
      count: '{count}',
      rateLabel: 'Full-use rate as low as',
      rateScenario: '2-seat example · 5 extra resets + 3 weekly refills',
      rateBasis: 'Using ¥1 per $1 of credit as the baseline, the initial $1,000 plus 8 full refills and two $100 boosts total $9,200 over 28 days.',
      rateTiming: 'Extra resets vary. Each restarts the 7-day clock. This example assumes you use every allowance in full before it resets or expires.'
    },
    inviteBoost: {
      newUser: 'New user offer',
      credit: 'free credit',
      shortRule: 'Earn {count} boost cards when a friend’s first monthly pass takes effect. Use them before your pass expires.',
      trialReward: 'Trial users',
      monthlyReward: 'Monthly members',
      title: 'Invite friends, earn boosts',
      rule: 'For each friend you refer, earn {count} boost cards when their first monthly pass takes effect. Use them before your current pass expires.',
      trial: 'Free trial',
      paid: 'Monthly pass',
      minimum: 'At least',
      maximum: 'Up to',
      invite: 'Invite now'
    },
    estimates: {
      title: 'How many tokens can you get for {budget}?',
      note: 'Estimates use data from the past 7 days and include cached tokens. Actual usage may vary.',
      manualNote: 'These figures are estimates. Actual token counts depend on how you use each model.',
      insufficient: 'Limited data',
      empty: 'No estimates available yet',
      failed: 'Couldn’t load estimates'
    },
    // User-focused value proposition
    heroSubtitle: 'One Key, All AI Models',
    heroDescription: 'No need to manage multiple subscriptions. Access Claude, GPT, Gemini and more with a single API key',
    tags: {
      subscriptionToApi: 'Subscription to API',
      stickySession: 'Session Persistence',
      realtimeBilling: 'Pay As You Go'
    },
    // Pain points section
    painPoints: {
      title: 'Sound Familiar?',
      items: {
        expensive: {
          title: 'High Subscription Costs',
          desc: 'Paying for multiple AI subscriptions that add up every month'
        },
        complex: {
          title: 'Account Chaos',
          desc: 'Managing scattered accounts and API keys across different platforms'
        },
        unstable: {
          title: 'Service Interruptions',
          desc: 'Single accounts hitting rate limits and disrupting your workflow'
        },
        noControl: {
          title: 'No Usage Control',
          desc: "Can't track where your money goes or limit team member usage"
        }
      }
    },
    // Solutions section
    solutions: {
      title: 'We Solve These Problems',
      subtitle: 'Three simple steps to stress-free AI access'
    },
    products: {
      title: 'Choose your plan',
      subtitle: '5% off when subscribing to any two plans together',
      status: {
        available: 'Available',
        pilot: 'Pilot',
        soon: 'Coming soon',
        sold_out: 'Sold out'
      },
      priceTbd: 'TBD',
      fromPrice: 'From',
      tierSeats: 'Tier',
      tierPrice: 'Price',
      tierQuota: 'Weekly quota',
      tierConcurrency: 'Parallel tasks',
      seats: '{n}-seat',
      viewRules: 'View detailed rules',
      contact: 'To subscribe, contact us on WeChat ({wechat}) or QQ ({qq}).',
      backHome: 'Back to home',
      rulesDoc: 'Rules',
      summary: 'Key rules',
      docPending: 'The detailed rules document is being written. Contact the conductor if you have questions.',
      notFound: 'Plan not found',
      gpt: {
        mark: 'G',
        name: 'Shared GPT',
        tagline: 'Share the cost of Codex subscriptions',
        priceUnit: '/ 28 days',
        highlight: 'Up to ${quota} per week',
        highlightPending: 'Loading prices',
        rules: {
          term: 'Your {days}-day plan starts with a full week of credits.',
          refill: 'Credits reset every {cycle} days.',
          boost: 'Each term includes {boosts} top-ups of {percent}% of your weekly credits.',
          officialReset: 'A provider reset also restores your credits. Your next reset follows {cycle} days later.',
          noCarry: 'Unused credits expire at the end of each cycle.'
        }
      },
      claudeWeekly: {
        mark: 'C',
        name: 'Claude Weekly',
        tagline: 'Access Opus 5.5 through Kiro',
        priceUnit: '/ week',
        highlight: '${quota} in credits · {rate}× rate',
        highlightPending: 'Loading prices',
        rules: {
          quota: 'Get ${quota} in credits when you activate your plan.',
          term: 'Valid for 7 days from activation.',
          models: 'Includes Opus 5.5. Fable models are excluded.',
          rate: 'Billed at {rate}× with no prompt caching.'
        }
      },
      gemini: {
        mark: '✦',
        name: 'Shared Gemini',
        tagline: 'Your own weekly Gemini credits',
        priceUnit: '/ 28 days',
        highlight: 'Up to ${quota} per week',
        highlightPending: 'Loading prices',
        rules: {
          term: 'Your {days}-day plan starts with a full week of credits.',
          refill: 'Credits reset every {cycle} days.',
          boost: 'Each term includes {boosts} top-ups of {percent}% of your weekly credits.',
          agyOnly: 'Available only in AGY CLI',
          noCarry: 'Unused credits expire at the end of each cycle.'
        }
      },
      dual: {
        mark: 'G+✦',
        name: 'GPT + Gemini',
        tagline: 'GPT and Gemini have separate concurrency limits.',
        priceUnit: '/ 28 days',
        highlight: 'Up to ${quota} per week each for GPT and Gemini',
        highlightPending: 'Loading prices',
        rules: {
          term: 'Your {days}-day plan starts with a full week of credits for both models.',
          refill: 'Both balances reset every {cycle} days.',
          boost: 'Each model gets {boosts} top-ups per term, each worth {percent}% of its weekly credits.',
          agyOnly: 'Gemini credits work only in AGY CLI.',
          noCarry: 'Unused credits expire at the end of each cycle.'
        }
      },
      claudeMonthly: {
        mark: 'C',
        name: 'Claude Monthly',
        tagline: 'A longer, steadier Claude plan',
        priceUnit: '/ month',
        highlight: 'Stay tuned',
        highlightPending: 'Stay tuned',
        rules: {
          term: 'Monthly term for longer coverage',
          models: 'Same core Claude models',
          pricing: 'Pricing and quota under review',
          notify: 'We will announce it when it launches'
        }
      }
    },
    features: {
      unifiedGateway: 'One-Click Access',
      unifiedGatewayDesc: 'Get a single API key to call all connected AI models. No separate applications needed.',
      multiAccount: 'Always Reliable',
      multiAccountDesc: 'Smart routing across multiple upstream accounts with automatic failover. Say goodbye to errors.',
      balanceQuota: 'Pay What You Use',
      balanceQuotaDesc: 'Usage-based billing with quota limits. Full visibility into team consumption.'
    },
    // Comparison section
    comparison: {
      title: 'Why Choose Us?',
      headers: {
        feature: 'Comparison',
        official: 'Official Subscriptions',
        us: 'Our Platform'
      },
      items: {
        pricing: {
          feature: 'Pricing',
          official: 'Fixed monthly fee, pay even if unused',
          us: 'Pay only for what you use'
        },
        models: {
          feature: 'Model Selection',
          official: 'Single provider only',
          us: 'Switch between models freely'
        },
        management: {
          feature: 'Account Management',
          official: 'Manage each service separately',
          us: 'Unified key, one dashboard'
        },
        stability: {
          feature: 'Stability',
          official: 'Single account rate limits',
          us: 'Multi-account pool, auto-failover'
        },
        control: {
          feature: 'Usage Control',
          official: 'Not available',
          us: 'Quotas & detailed analytics'
        }
      }
    },
    providers: {
      title: 'Supported AI Models',
      description: 'One API, Multiple Choices',
      supported: 'Supported',
      soon: 'Soon',
      claude: 'Claude',
      gemini: 'Gemini',
      antigravity: 'Antigravity',
      more: 'More'
    },
    // CTA section
    cta: {
      title: 'Ready to Get Started?',
      description: 'Sign up now and get free trial credits to experience seamless AI access',
      button: 'Sign Up Free'
    },
    footer: {
      allRightsReserved: 'All rights reserved.'
    }
  },

  // Key Usage Query Page
  keyUsage: {
    title: 'API Key Usage',
    subtitle: 'Enter your API Key to view real-time spending and usage status',
    placeholder: 'sk-ant-mirror-xxxxxxxxxxxx',
    query: 'Query',
    querying: 'Querying...',
    privacyNote: 'Your Key is processed locally in the browser and will not be stored',
    dateRange: 'Date Range:',
    dateRangeToday: 'Today',
    dateRange7d: '7 Days',
    dateRange30d: '30 Days',
    dateRange90d: '90 Days',
    dateRangeCustom: 'Custom',
    apply: 'Apply',
    used: 'Used',
    detailInfo: 'Detail Information',
    tokenStats: 'Token Statistics',
    dailyDetail: 'Daily Detail',
    modelStats: 'Model Usage Statistics',
    // Table headers
    date: 'Date',
    model: 'Model',
    requests: 'Requests',
    inputTokens: 'Input Tokens',
    outputTokens: 'Output Tokens',
    cacheCreationTokens: 'Cache Creation',
    cacheReadTokens: 'Cache Read',
    cacheWriteTokens: 'Cache Write',
    totalTokens: 'Total Tokens',
    cost: 'Cost',
    // Status
    quotaMode: 'Key Quota Mode',
    walletBalance: 'Wallet Balance',
    // Ring card titles
    totalQuota: 'Total Quota',
    limit5h: '5-Hour Limit',
    limitDaily: 'Daily Limit',
    limit7d: '7-Day Limit',
    limitWeekly: 'Weekly Limit',
    limitMonthly: 'Monthly Limit',
    // Detail rows
    remainingQuota: 'Remaining Quota',
    expiresAt: 'Expires At',
    todayExpires: '(expires today)',
    daysLeft: '({days} days)',
    usedQuota: 'Used Quota',
    resetNow: 'Resetting soon',
    subscriptionType: 'Subscription Type',
    billingType: 'Billing Type',
    subscriptionExpires: 'Subscription Expires',
    // Usage stat cells
    todayRequests: 'Today Requests',
    todayInputTokens: 'Today Input',
    todayOutputTokens: 'Today Output',
    todayTokens: 'Today Tokens',
    todayCacheCreation: 'Today Cache Creation',
    todayCacheRead: 'Today Cache Read',
    todayCost: 'Today Cost',
    rpmTpm: 'RPM / TPM',
    totalRequests: 'Total Requests',
    totalInputTokens: 'Total Input',
    totalOutputTokens: 'Total Output',
    totalTokensLabel: 'Total Tokens',
    totalCacheCreation: 'Total Cache Creation',
    totalCacheRead: 'Total Cache Read',
    totalCost: 'Total Cost',
    avgDuration: 'Avg Duration',
    // Messages
    enterApiKey: 'Please enter an API Key',
    querySuccess: 'Query successful',
    queryFailed: 'Query failed',
    queryFailedRetry: 'Query failed, please try again later',
    noDailyUsage: 'No daily usage data',
  },

  // Setup Wizard
  setup: {
    title: 'Sub2API Setup',
    description: 'Configure your Sub2API instance',
    database: {
      title: 'Database Configuration',
      description: 'Connect to your PostgreSQL database',
      host: 'Host',
      port: 'Port',
      username: 'Username',
      password: 'Password',
      databaseName: 'Database Name',
      sslMode: 'SSL Mode',
      passwordPlaceholder: 'Password',
      ssl: {
        disable: 'Disable',
        require: 'Require',
        verifyCa: 'Verify CA',
        verifyFull: 'Verify Full'
      }
    },
    redis: {
      title: 'Redis Configuration',
      description: 'Connect to your Redis server',
      host: 'Host',
      port: 'Port',
      username: 'Username (optional)',
      password: 'Password (optional)',
      database: 'Database',
      usernamePlaceholder: 'Leave empty for default user',
      passwordPlaceholder: 'Password',
      enableTls: 'Enable TLS',
      enableTlsHint: 'Use TLS when connecting to Redis (public CA certs)'
    },
    admin: {
      title: 'Admin Account',
      description: 'Create your administrator account',
      email: 'Email',
      password: 'Password',
      confirmPassword: 'Confirm Password',
      passwordPlaceholder: 'Min 8 characters',
      confirmPasswordPlaceholder: 'Confirm password',
      passwordMismatch: 'Passwords do not match'
    },
    ready: {
      title: 'Ready to Install',
      description: 'Review your configuration and complete setup',
      database: 'Database',
      redis: 'Redis',
      adminEmail: 'Admin Email'
    },
    status: {
      testing: 'Testing...',
      success: 'Connection Successful',
      testConnection: 'Test Connection',
      installing: 'Installing...',
      completeInstallation: 'Complete Installation',
      completed: 'Installation completed!',
      redirecting: 'Redirecting to login page...',
      restarting: 'Service is restarting, please wait...',
      timeout: 'Service restart is taking longer than expected. Please refresh the page manually.'
    }
  },

  // Common
}
