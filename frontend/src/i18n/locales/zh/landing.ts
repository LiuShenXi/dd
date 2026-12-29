export default {
  batchImageGuide: {
    title: '图片批量生成',
    description: '一次提交多条提示词，任务完成后可统一下载图片结果'
  },
  // Home Page
  home: {
    viewDocs: '查看文档',
    docs: '文档',
    resources: {
      pricing: '套餐对比',
      guides: '使用教程',
      faq: '常见问题',
      updates: '更新公告',
      about: '关于我们',
      updated: '更新于 {date}',
      related: '相关内容',
      priceTable: '价格与额度',
      amount: '站内额度',
      cycle: '每 {days} 天',
      term: '{days} 天',
      concurrency: '默认并发',
      dualConcurrency: '单边并发',
      quotaNote: '¥ 是人民币售价，$ 是站内用量额度。',
      dualNote: '双拼额度和并发按 GPT、Gemini 分别计算。',
      priceError: '暂时无法读取套餐价格。',
      loadError: '暂时无法加载页面。',
      adminOnly: '仅管理员可见',
      noPlans: '暂无公开套餐。',
      retry: '重新加载',
      missing: '找不到这个页面'
    },
    switchToLight: '切换到浅色模式',
    switchToDark: '切换到深色模式',
    dashboard: '控制台',
    login: '登录',
    getStarted: '立即开始',
    goToDashboard: '进入控制台',
    activatePass: '自助开通',
    activatePassHint: '选购拼车月卡，付款后回站兑码开通。',
    resets: {
      previousMonth: '上月重置次数：',
      currentMonth: '本月已重置：',
      count: '{count} 次',
      rateLabel: '满额使用折算倍率低至',
      rateScenario: '2 人车示例 · 5 次额外重置 + 3 次自然补额',
      rateBasis: '按 1 元充 1 刀折算。28 天内，开通时有 1,000 刀，之后补满 8 次，再加上 2 次各 100 刀的加油额度，合计 9,200 刀。',
      rateTiming: '本例假设每段额度都用完。额外重置次数不固定，每次重置后要再过 7 天才会自然补额。'
    },
    inviteBoost: {
      newUser: '新用户可领',
      credit: '免费额度',
      shortRule: '每位受邀好友的首张正式月卡生效后，你可领 {count} 张加油卡，本期订阅内有效。',
      trialReward: '体验卡用户可得',
      monthlyReward: '正式月卡用户可得',
      title: '邀请好友，领加油卡',
      rule: '每邀请一位好友注册，对方的首张正式月卡生效后，你就能获得 {count} 张加油卡，本期订阅内有效。',
      trial: '免费体验用户',
      paid: '正式月卡用户',
      minimum: '至少',
      maximum: '最高',
      invite: '立即邀请'
    },
    estimates: {
      title: '{budget} 额度能用多少 Token？',
      note: '基于过去 7 天数据估算。仅供参考，含缓存 Token，实际结果因使用方式而异。',
      manualNote: '以上为参考估算，实际可用 Token 数因使用方式而异。',
      insufficient: '样本不足',
      empty: '暂无可用的模型估算',
      failed: '暂时无法获取估算'
    },
    // 新增：面向用户的价值主张
    heroSubtitle: '一个密钥，畅用多个 AI 模型',
    heroDescription: '无需管理多个订阅账号，一站式接入 Claude、GPT、Gemini 等主流 AI 服务',
    tags: {
      subscriptionToApi: '订阅转 API',
      stickySession: '会话保持',
      realtimeBilling: '按量计费'
    },
    // 用户痛点区块
    painPoints: {
      title: '你是否也遇到这些问题？',
      items: {
        expensive: {
          title: '订阅费用高',
          desc: '每个 AI 服务都要单独订阅，每月支出越来越多'
        },
        complex: {
          title: '多账号难管理',
          desc: '不同平台的账号、密钥分散各处，管理起来很麻烦'
        },
        unstable: {
          title: '服务不稳定',
          desc: '单一账号容易触发限制，影响正常使用'
        },
        noControl: {
          title: '用量无法控制',
          desc: '不知道钱花在哪了，也无法限制团队成员的使用'
        }
      }
    },
    // 解决方案区块
    solutions: {
      title: '我们帮你解决',
      subtitle: '简单三步，开始省心使用 AI'
    },
    products: {
      title: '选择你的车次',
      subtitle: '同时开通任意两订阅享 95 折优惠',
      status: {
        available: '在售',
        pilot: '试点中',
        soon: '即将推出',
        sold_out: '已售罄'
      },
      priceTbd: '待定',
      fromPrice: '起',
      tierSeats: '档位',
      tierPrice: '价格',
      tierQuota: '每周额度',
      tierConcurrency: '并发数',
      seats: '{n} 人车',
      viewRules: '查看详细规则',
      contact: '开通请加列车长微信 {wechat} 或 QQ {qq}',
      backHome: '返回首页',
      rulesDoc: '规则说明',
      summary: '规则要点',
      docPending: '详细规则文档正在编写中，有疑问可以先联系列车长。',
      notFound: '没有找到这个车次',
      gpt: {
        mark: 'G',
        name: 'GPT 拼车',
        tagline: 'Codex 官方订阅号池，多人分摊',
        priceUnit: '起 / 28 天',
        highlight: '每周最高 ${quota} 额度',
        highlightPending: '价格加载中',
        rules: {
          term: '会员有效期 {days} 天，开通即发放首周额度',
          refill: '每 {cycle} 天自然补满一次额度',
          boost: '每期含 {boosts} 次加油，每次加当周额度的 {percent}%',
          officialReset: '官方重置时同步补满，下次补满顺延 {cycle} 天',
          noCarry: '当期未用完的额度不结转'
        }
      },
      claudeWeekly: {
        mark: 'C',
        name: 'Claude 周卡',
        tagline: 'Kiro Claude，支持 Opus 5.5',
        priceUnit: '/ 周',
        highlight: '${quota} 额度 · {rate} 倍率',
        highlightPending: '价格加载中',
        rules: {
          quota: '开通即发放 ${quota} 额度',
          term: '有效期 7 × 24 小时',
          models: '支持 Opus 5.5，不含 Fable 模型',
          rate: '{rate} 倍率计费，无缓存'
        }
      },
      gemini: {
        mark: '✦',
        name: 'Gemini 拼车',
        tagline: 'Gemini 号池，独立周额度',
        priceUnit: '起 / 28 天',
        highlight: '每周最高 ${quota} 额度',
        highlightPending: '价格加载中',
        rules: {
          term: '会员有效期 {days} 天，开通即发放首周额度',
          refill: '每 {cycle} 天自然补满一次额度',
          boost: '每期含 {boosts} 次加油，每次加当周额度的 {percent}%',
          agyOnly: '只能在 AGY CLI 中使用',
          noCarry: '当期未用完的额度不结转'
        }
      },
      dual: {
        mark: '双',
        name: 'GPT + Gemini 双拼',
        tagline: 'GPT 与 Gemini 并发独立，互不占用',
        priceUnit: '起 / 28 天',
        highlight: '每周最高 GPT ${quota} + Gemini ${quota}',
        highlightPending: '价格加载中',
        rules: {
          term: '会员有效期 {days} 天，开通即同时发放 GPT 与 Gemini 首周额度',
          refill: '每 {cycle} 天自然补满一次双边额度',
          boost: '双边每期各含 {boosts} 次加油，每次加当周额度的 {percent}%',
          agyOnly: 'Gemini 额度只能在 AGY CLI 中使用',
          noCarry: '当期未用完的额度不结转'
        }
      },
      claudeMonthly: {
        mark: 'C',
        name: 'Claude 月卡',
        tagline: '更长周期，更稳的 Claude 额度',
        priceUnit: '/ 月',
        highlight: '敬请期待',
        highlightPending: '敬请期待',
        rules: {
          term: '按月开通，周期更长',
          models: '同样支持 Claude 主力模型',
          pricing: '价格与额度正在评估',
          notify: '上线后会通过公告通知'
        }
      }
    },
    features: {
      unifiedGateway: '一键接入',
      unifiedGatewayDesc: '获取一个 API 密钥，即可调用所有已接入的 AI 模型，无需分别申请。',
      multiAccount: '稳定可靠',
      multiAccountDesc: '智能调度多个上游账号，自动切换和负载均衡，告别频繁报错。',
      balanceQuota: '用多少付多少',
      balanceQuotaDesc: '按实际使用量计费，支持设置配额上限，团队用量一目了然。'
    },
    // 优势对比
    comparison: {
      title: '为什么选择我们？',
      headers: {
        feature: '对比项',
        official: '官方订阅',
        us: '本平台'
      },
      items: {
        pricing: {
          feature: '付费方式',
          official: '固定月费，用不完也付',
          us: '按量付费，用多少付多少'
        },
        models: {
          feature: '模型选择',
          official: '单一服务商',
          us: '多模型随意切换'
        },
        management: {
          feature: '账号管理',
          official: '每个服务单独管理',
          us: '统一密钥，一站管理'
        },
        stability: {
          feature: '服务稳定性',
          official: '单账号易触发限制',
          us: '多账号池，自动切换'
        },
        control: {
          feature: '用量控制',
          official: '无法限制',
          us: '可设配额、查明细'
        }
      }
    },
    providers: {
      title: '已支持的 AI 模型',
      description: '一个 API，多种选择',
      supported: '已支持',
      soon: '即将推出',
      claude: 'Claude',
      gemini: 'Gemini',
      antigravity: 'Antigravity',
      more: '更多'
    },
    // CTA 区块
    cta: {
      title: '准备好开始了吗？',
      description: '注册即可获得免费试用额度，体验一站式 AI 服务',
      button: '免费注册'
    },
    footer: {
      allRightsReserved: '保留所有权利。'
    }
  },

  // Key Usage Query Page
  keyUsage: {
    title: 'API Key 用量查询',
    subtitle: '输入您的 API Key 以查看实时消费金额与使用状态',
    placeholder: 'sk-ant-mirror-xxxxxxxxxxxx',
    query: '查询',
    querying: '查询中...',
    privacyNote: '您的 Key 仅在浏览器本地处理，不会被存储',
    dateRange: '统计范围:',
    dateRangeToday: '今日',
    dateRange7d: '7 天',
    dateRange30d: '30 天',
    dateRange90d: '90 天',
    dateRangeCustom: '自定义',
    apply: '应用',
    used: '已使用',
    detailInfo: '详细信息',
    tokenStats: 'Token 统计',
    dailyDetail: '按日明细',
    modelStats: '模型用量统计',
    // Table headers
    date: '日期',
    model: '模型',
    requests: '请求数',
    inputTokens: '输入 Tokens',
    outputTokens: '输出 Tokens',
    cacheCreationTokens: '缓存创建',
    cacheReadTokens: '缓存读取',
    cacheWriteTokens: '缓存写入',
    totalTokens: '总 Tokens',
    cost: '费用',
    // Status
    quotaMode: 'Key 限额模式',
    walletBalance: '钱包余额',
    // Ring card titles
    totalQuota: '总额度',
    limit5h: '5 小时限额',
    limitDaily: '日限额',
    limit7d: '7 天限额',
    limitWeekly: '周限额',
    limitMonthly: '月限额',
    // Detail rows
    remainingQuota: '剩余额度',
    expiresAt: '过期时间',
    todayExpires: '(今日到期)',
    daysLeft: '({days} 天)',
    usedQuota: '已用额度',
    resetNow: '即将重置',
    subscriptionType: '订阅类型',
    billingType: '计费方式',
    subscriptionExpires: '订阅到期',
    // Usage stat cells
    todayRequests: '今日请求',
    todayInputTokens: '今日输入',
    todayOutputTokens: '今日输出',
    todayTokens: '今日 Tokens',
    todayCacheCreation: '今日缓存创建',
    todayCacheRead: '今日缓存读取',
    todayCost: '今日费用',
    rpmTpm: 'RPM / TPM',
    totalRequests: '累计请求',
    totalInputTokens: '累计输入',
    totalOutputTokens: '累计输出',
    totalTokensLabel: '累计 Tokens',
    totalCacheCreation: '累计缓存创建',
    totalCacheRead: '累计缓存读取',
    totalCost: '累计费用',
    avgDuration: '平均耗时',
    // Messages
    enterApiKey: '请输入 API Key',
    querySuccess: '查询成功',
    queryFailed: '查询失败',
    queryFailedRetry: '查询失败，请稍后重试',
    noDailyUsage: '暂无按日用量数据',
  },

  // Setup Wizard
  setup: {
    title: 'Sub2API 安装向导',
    description: '配置您的 Sub2API 实例',
    database: {
      title: '数据库配置',
      description: '连接到您的 PostgreSQL 数据库',
      host: '主机',
      port: '端口',
      username: '用户名',
      password: '密码',
      databaseName: '数据库名称',
      sslMode: 'SSL 模式',
      passwordPlaceholder: '密码',
      ssl: {
        disable: '禁用',
        require: '要求',
        verifyCa: '验证 CA',
        verifyFull: '完全验证'
      }
    },
    redis: {
      title: 'Redis 配置',
      description: '连接到您的 Redis 服务器',
      host: '主机',
      port: '端口',
      username: '用户名（可选）',
      password: '密码（可选）',
      database: '数据库',
      usernamePlaceholder: '默认用户留空',
      passwordPlaceholder: '密码',
      enableTls: '启用 TLS',
      enableTlsHint: '连接 Redis 时使用 TLS（公共 CA 证书）'
    },
    admin: {
      title: '管理员账户',
      description: '创建您的管理员账户',
      email: '邮箱',
      password: '密码',
      confirmPassword: '确认密码',
      passwordPlaceholder: '至少 8 个字符',
      confirmPasswordPlaceholder: '确认密码',
      passwordMismatch: '密码不匹配'
    },
    ready: {
      title: '准备安装',
      description: '检查您的配置并完成安装',
      database: '数据库',
      redis: 'Redis',
      adminEmail: '管理员邮箱'
    },
    status: {
      testing: '测试中...',
      success: '连接成功',
      testConnection: '测试连接',
      installing: '安装中...',
      completeInstallation: '完成安装',
      completed: '安装完成！',
      redirecting: '正在跳转到登录页面...',
      restarting: '服务正在重启，请稍候...',
      timeout: '服务重启时间超出预期，请手动刷新页面。'
    }
  },

  // Common
}
