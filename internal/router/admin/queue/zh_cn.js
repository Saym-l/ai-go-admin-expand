// asynqmon 界面汉化脚本
//
// asynqmon 为编译打包的 React SPA，无多语言机制。本脚本注入 index.html，
// 通过 MutationObserver 将渲染出的英文文本节点/属性替换为中文，不触碰
// JS 逻辑代码，因此对应用行为零影响。词条按 asynqmon v0.7.2 整理。
(function () {
	'use strict'

	// 精确匹配词条（trim 后全等）
	var EXACT = {
		// 页面标题
		'Asynq - Monitoring': '队列监控',

		// 导航菜单
		'Queues': '队列',
		'Schedulers': '调度项',
		'Servers': '工作节点',
		'Metrics': '指标',
		'Settings': '设置',
		'Send Feedback': '问题反馈',

		// 任务状态
		'Pending': '待处理',
		'Active': '执行中',
		'Scheduled': '计划中',
		'Retry': '待重试',
		'Archived': '已归档',
		'Completed': '已完成',
		'Aggregating': '聚合中',
		'Orphaned': '孤儿',
		'Canceling': '取消中',
		'Running': '运行中',
		'Paused': '已暂停',

		// 状态词小写形式（图表图例、表格状态列的数据值）
		'active': '执行中',
		'pending': '待处理',
		'scheduled': '计划中',
		'retry': '待重试',
		'archived': '已归档',
		'completed': '已完成',
		'aggregating': '聚合中',
		'paused': '已暂停',
		'succeeded': '成功',
		'failed': '失败',

		// 操作按钮
		'Actions': '操作',
		'Archive': '归档',
		'Archive All': '全部归档',
		'Delete': '删除',
		'Delete All': '全部删除',
		'Run': '立即执行',
		'Run All': '全部执行',
		'Cancel': '取消',
		'Cancel All': '全部取消',
		'Pause': '暂停',
		'Resume': '恢复',
		'More Actions': '更多操作',
		'Select Option': '选择操作',
		'Options': '选项',
		'Enter': '确定',
		'Go Back': '返回',
		'ID:': 'ID：',
		'Type:': '类型：',
		'State:': '状态：',
		'Queue:': '队列：',
		'Retry:': '重试：',
		'Timeout:': '超时：',
		'Deadline:': '截止时间：',
		'Payload:': '载荷：',
		'Group:': '分组：',
		'Max Retry:': '最大重试：',
		'Last Error:': '最近错误：',
		'Last Failed:': '最近失败：',
		'See History': '查看历史',
		'Show Details': '展开详情',
		'Hide Details': '收起详情',
		'Copy full ID to clipboard': '复制完整 ID',
		'You can\'t undo this action.': '此操作无法撤销。',
		'Queue is not empty': '队列不为空',
		'Queue name': '队列名称',
		'Please select group': '请选择分组',
		'Select group': '选择分组',
		'No options': '无选项',
		'Selected group is empty.': '所选分组为空。',

		// 表格列头与标签
		'Queue': '队列',
		'State': '状态',
		'Size': '任务数',
		'Latency': '延迟',
		'Memory usage': '内存占用',
		'Memory': '内存',
		'Processed': '已处理',
		'Failed': '失败',
		'Succeeded': '成功',
		'Error Rate': '错误率',
		'Error rate': '错误率',
		'Active Workers': '活跃 Worker',
		'Status': '状态',
		'Group': '分组',
		'Priority': '优先级',
		'Task ID': '任务 ID',
		'Type': '类型',
		'Payload': '载荷',
		'Result': '结果',
		'Started': '开始时间',
		'Deadline': '截止时间',
		'Server': '节点',
		'Entry ID': '条目 ID',
		'Spec': 'Cron 表达式',
		'Next Enqueue': '下次入队',
		'Prev Enqueue': '上次入队',
		'Last Error': '最近错误',
		'Last Failed': '最近失败时间',
		'Retried': '已重试次数',
		'Max Retry': '最大重试次数',
		'Error': '错误',
		'Info': '信息',
		'Task Payload': '任务载荷',
		'Task Info': '任务信息',
		'rows per page': '每页行数',
		'Rows per page:': '每页行数：',
		'next page': '下一页',
		'previous page': '上一页',
		'first page': '第一页',
		'last page': '最后一页',
		'Search by ID': '按 ID 搜索',

		// 队列概览
		'Queue Size': '队列大小',
		'Queue Latency': '队列延迟',
		'Queue Memory Usage (approx)': '队列内存占用（近似）',
		'Latency of queue, measured by the oldest pending task in the queue.': '队列延迟，以队列中最老的待处理任务衡量。',
		'Total number of tasks in a given queue.': '指定队列中的任务总数。',
		'Total number of tasks in the queue': '队列中的任务总数',
		'Number of pending tasks in a given queue.': '指定队列中待处理任务的数量。',
		'Number of retry tasks in a given queue.': '指定队列中待重试任务的数量。',
		'Number of archived tasks in a given queue.': '指定队列中已归档任务的数量。',
		'Queue Location in Cluster': '队列在集群中的位置',
		'Node Addresses': '节点地址',
		'Pending Tasks': '待处理任务',
		'Retry Tasks': '待重试任务',
		'Archived Tasks': '已归档任务',
		'Strict Priority:': '严格优先级：',
		'Currently: Every': '当前：每',
		'Always': '总是',
		'Never': '从不',
		'Task groups': '任务分组',
		'Tasks': '任务',
		'run': '运行中',
		'running': '运行中',
		'Oops!': '出错了！',
		'404 - Page Not Found': '404 - 页面不存在',
		'Connected to:': '已连接：',

		// 详情页
		'Next Process Time:': '下次处理时间：',
		'Last Failure:': '最近失败：',
		'Command Output': '命令输出',

		// Dashboard / 指标
		'Tasks Processed': '任务处理量',
		'Tasks Failed': '任务失败量',
		'Queue size': '队列大小',
		'Queue state': '队列状态',
		'Number of tasks failed per second.': '每秒失败的任务数量。',
		'Number of tasks processed (both succeeded and failed) per second.': '每秒处理的任务数量（含成功与失败）。',
		'Total number of tasks processed in a given day (UTC)': '单日处理的任务总数（UTC）',
		'Rate of task failures': '任务失败率',
		'Realtime': '实时',
		'Real Time': '实时',
		'Historical': '历史',
		'Today': '今天',
		'Last 7d': '近 7 天',
		'Last 30d': '近 30 天',
		'Last 90d': '近 90 天',
		'Custom Duration': '自定义时长',
		'Custom End Time': '自定义截止时间',
		'Freeze at now': '定格在当前时刻',
		'Duration invalid': '时长无效',
		'End time invalid': '截止时间无效',
		'Duration': '时长',
		'End Time': '截止时间',
		'Recent History': '近期历史',
		'Process In': '执行倒计时',
		'Retry In': '重试倒计时',
		'Failed to get metrics data:': '获取指标数据失败：',

		// Redis 信息
		'Redis Info': 'Redis 信息',
		'Redis Cluster Info': 'Redis 集群信息',
		'CLUSTER INFO': '集群信息',
		'CLUSTER NODES': '集群节点',
		'Used Memory': '已用内存',
		'Peak Memory Used': '内存峰值',
		'Memory Fragmentation Ratio': '内存碎片率',
		'Connections': '连接',
		'Connected Clients': '客户端连接数',
		'Connected Replicas': '副本连接数',
		'Persistence': '持久化',
		'Last Save to Disk': '上次落盘时间',
		'Number of Changes Since Last Dump': '上次转储后的变更数',
		'Version': '版本',
		'Uptime': '运行时间',

		// 工作节点 / 调度项
		'Scheduler Entries': '调度条目',
		'active workers': '活跃 Worker',

		// 设置页
		'Dark Theme': '深色主题',
		'Polling Interval': '轮询间隔',
		'Web UI will fetch live data with the specified interval': 'Web UI 将按指定间隔获取实时数据',
		'System Default': '跟随系统',

		// 空状态与错误
		'No servers found at this time.': '当前未发现工作节点。',
		'No entries found at this time.': '当前暂无条目。',
		'See the logs for details': '详见日志',
		'Unknown error occurred. See the logs for details.': '发生未知错误，详见日志。',
		'error: no error response data available': '错误：无错误响应数据',
		'just now': '刚刚',
		'now': '刚刚',
		'None': '无',
		'Page Not Found': '页面不存在',

		// 单任务操作 snackbar（无参）
		'Pending task deleted': '待处理任务已删除',
		'Scheduled task deleted': '计划中任务已删除',
		'Aggregating task deleted': '聚合中任务已删除',
		'Retry task deleted': '待重试任务已删除',
		'Archived task deleted': '已归档任务已删除',
		'Completed task deleted': '已完成任务已删除',
		'Scheduled task is now pending': '计划中任务已转为待处理',
		'Retry task is now pending': '待重试任务已转为待处理',
		'Archived task is now pending': '已归档任务已转为待处理',
		'Aggregating task is now pending': '聚合中任务已转为待处理',
		'Pending task is now archived': '待处理任务已归档',
		'Scheduled task is now archived': '计划中任务已归档',
		'Retry task is now archived': '待重试任务已归档',
		'Aggregating task is now archived': '聚合中任务已归档',
		'All pending tasks deleted': '全部待处理任务已删除',
		'All scheduled tasks deleted': '全部计划中任务已删除',
		'All retry tasks deleted': '全部待重试任务已删除',
		'All archived tasks deleted': '全部已归档任务已删除',
		'All completed tasks deleted': '全部已完成任务已删除',
		'All pending tasks are now archived': '全部待处理任务已归档',
		'All scheduled tasks are now archived': '全部计划中任务已归档',
		'All scheduled tasks are now pending': '全部计划中任务已转为待处理',
		'All retry tasks are now pending': '全部待重试任务已转为待处理',
		'All retry tasks are now archived': '全部待重试任务已归档',
		'All archived tasks are now pending': '全部已归档任务已转为待处理',

		// aria-label（无障碍，不可见）
		'select all tasks shown in the table': '选中表格中显示的全部任务',
		'expand row': '展开行',
		'actions': '操作',
		'select option': '选择项',
		'open drawer': '打开抽屉',
		'close': '关闭',
		'theme preference': '主题偏好',
		'split button': '拆分按钮',
		'shift buttons': '移位按钮',
		'queues overview table': '队列概览表',
		'queue location table': '队列位置表',
		'server info table': '节点信息表',
		'scheduler entries table': '调度条目表',
		'scheduler enqueue events table': '调度入队事件表',
		'breadcrumb': '面包屑',
		'filter': '筛选',
	}

	// 状态词映射（动态模板用）
	var STATE = {
		active: '执行中', pending: '待处理', scheduled: '计划中', retry: '待重试',
		archived: '已归档', completed: '已完成', aggregating: '聚合中',
	}

	var hasOwn = Object.prototype.hasOwnProperty

	// 时长格式转换：3h2m5s → 3时2分5秒；2 days → 2天
	function cnvDur(s) {
		return s
			.replace(/(\d+)\s*days?/g, '$1天')
			.replace(/(\d+)h/g, '$1时')
			.replace(/(\d+)m/g, '$1分')
			.replace(/(\d+)s/g, '$1秒')
	}

	// 正则规则（参数化文案），按序匹配
	var RULES = [
		// 时间：仅匹配合法时长格式（in 3h2m5s / 5m3s ago / 2 days ago），避免误改写英文报错信息
		[/^in (\d+\s*days?(?:\s+\d+[hms])*|(?:\d+h)?(?:\d+m)?(?:\d+s)?)$/, function (m) { return cnvDur(m[1]) + '后' }],
		[/^(\d+\s*days?(?:\s+\d+[hms])*|(?:\d+h)?(?:\d+m)?(?:\d+s)?)( ago)$/, function (m) { return cnvDur(m[1]) + '前' }],
		// 独立时长字符串（stringifyDuration 直接展示，如 Redis 运行时间）
		[/^(\d+) days?$/, function (m) { return m[1] + ' 天' }],
		[/^(\d+h)?(\d+m)?(\d+)s$/, function (m) { return cnvDur(m[0]) }],
		// 设置页：Currently: Every 8 seconds（JSX 插值复合句）
		[/^Currently: Every (\d+) seconds?$/, function (m) { return '当前：每 ' + m[1] + ' 秒' }],
		[/^(\d+) seconds?$/, function (m) { return m[1] + ' 秒' }],
		// 批量操作 snackbar
		[/^(\d+) (pending|scheduled|retry|archived|aggregating|completed) tasks? deleted$/, function (m) { return '已删除 ' + m[1] + ' 个' + (hasOwn.call(STATE, m[2]) ? STATE[m[2]] : m[2]) + '任务' }],
		[/^(\d+) retry tasks? (?:is|are) now pending$/, function (m) { return m[1] + ' 个待重试任务已转为待处理' }],
		[/^(\d+) retry tasks? (?:is|are) now archived$/, function (m) { return m[1] + ' 个待重试任务已归档' }],
		[/^Cancelation signal sent to (\d+) tasks?$/, function (m) { return '已向 ' + m[1] + ' 个任务发送取消信号' }],
		[/^Cancelation signal sent to all tasks in (.+) queue$/, function (m) { return '已向队列 ' + m[1] + ' 中的全部任务发送取消信号' }],
		[/^All tasks in group (.+?) ?are now pending$/, function (m) { return '分组 ' + m[1] + ' 中的全部任务已转为待处理' }],
		[/^All tasks in group (.+) are now archived$/, function (m) { return '分组 ' + m[1] + ' 中的全部任务已归档' }],
		[/^All tasks in group (.+) deleted$/, function (m) { return '分组 ' + m[1] + ' 中的全部任务已删除' }],
		// 空状态
		[/^No (\w+) tasks at this time\.$/, function (m) { return '当前暂无' + (hasOwn.call(STATE, m[1]) ? STATE[m[1]] : m[1]) + '任务。' }],
		// 分页：1–10 of 25
		[/^(\d+)[–-](\d+) of (\d+)$/, function (m) { return '第 ' + m[1] + '–' + m[2] + ' 条，共 ' + m[3] + ' 条' }],
		[/^(\d+)[–-](\d+) of more than (\d+)$/, function (m) { return '第 ' + m[1] + '–' + m[2] + ' 条，超过 ' + m[3] + ' 条' }],
		// 活跃度：N active workers
		[/^(\d+) active workers$/, function (m) { return m[1] + ' 个活跃 Worker' }],
	]

	// 需要翻译的属性
	var ATTRS = ['title', 'placeholder', 'aria-label']

	function translateText(text) {
		if (!text) return text
		var trimmed = text.trim()
		if (!trimmed || !/[A-Za-z]/.test(trimmed)) return text
		var zh = hasOwn.call(EXACT, trimmed) ? EXACT[trimmed] : null
		if (!zh) {
			for (var i = 0; i < RULES.length; i++) {
				var m = trimmed.match(RULES[i][0])
				if (m) { zh = RULES[i][1](m); break }
			}
		}
		if (!zh) return text
		// 保留原文本首尾空白，避免破坏布局间距
		var lead = text.match(/^\s*/)[0]
		var tail = text.match(/\s*$/)[0]
		return lead + zh + tail
	}

	function hasOnlyTextDescendants(el) {
		for (var i = 0; i < el.childNodes.length; i++) {
			if (el.childNodes[i].nodeType !== Node.TEXT_NODE) return false
		}
		return el.childNodes.length > 0
	}

	// 元素整体翻译：后代全为文本节点时拼接匹配复合句。
	// 命中则记录原始各文本节点片段，并将译文写入首个文本节点、清空其余
	// （不增删节点，避免破坏 React 持有的节点引用；后续单个插值文本更新时基于原始片段重译）
	function tryTranslateElement(el) {
		if (!hasOnlyTextDescendants(el)) return false
		var count = el.childNodes.length
		var parts = el.__agOrigParts
		if (parts && parts.length === count) {
			// 已翻译过的复合句：合并 React 新写入的文本节点变化
			for (var k = 0; k < count; k++) {
				var cur = el.childNodes[k].nodeValue
				if (k === 0) {
					if (cur !== el.__agRendered) parts[0] = cur
				} else if (cur !== '') {
					parts[k] = cur
				}
			}
		} else {
			parts = []
			for (var i = 0; i < count; i++) parts.push(el.childNodes[i].nodeValue)
		}
		var full = parts.join('')
		var zh = translateText(full)
		if (zh === full) return false
		el.__agOrigParts = parts
		el.__agRendered = zh
		el.childNodes[0].nodeValue = zh
		for (var j = 1; j < count; j++) el.childNodes[j].nodeValue = ''
		return true
	}

	function walkTextNodes(root, cb) {
		if (root.nodeType === Node.TEXT_NODE) { cb(root); return }
		if (root.nodeType !== Node.ELEMENT_NODE && root.nodeType !== Node.DOCUMENT_NODE) return
		if (root.nodeType === Node.ELEMENT_NODE) {
			var tag = root.tagName
			if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'TEXTAREA' || tag === 'CODE' || tag === 'PRE') return
			// 复合句优先：整体命中则不再深入
			if (root.childNodes.length > 1 && tryTranslateElement(root)) return
		}
		var children = root.childNodes
		for (var i = 0; i < children.length; i++) walkTextNodes(children[i], cb)
	}

	function translateNode(textNode) {
		var orig = textNode.nodeValue
		var zh = translateText(orig)
		if (zh !== orig) textNode.nodeValue = zh
	}

	function translateAttrs(el) {
		if (el.nodeType !== Node.ELEMENT_NODE) return
		for (var i = 0; i < ATTRS.length; i++) {
			var attr = ATTRS[i]
			var val = el.getAttribute(attr)
			if (val) {
				var zh = translateText(val)
				if (zh !== val) el.setAttribute(attr, zh)
			}
		}
	}

	function translateTree(root) {
		walkTextNodes(root, translateNode)
		if (root.nodeType === Node.ELEMENT_NODE || root.nodeType === Node.DOCUMENT_NODE) {
			var els = root.querySelectorAll ? root.querySelectorAll('[title],[placeholder],[aria-label]') : []
			for (var i = 0; i < els.length; i++) translateAttrs(els[i])
			if (root.nodeType === Node.ELEMENT_NODE) translateAttrs(root)
		}
	}

	function bootstrap() {
		translateTree(document.documentElement)
		var scheduled = false
		var pending = new Set()
		function flush() {
			scheduled = false
			var nodes = Array.from(pending)
			pending.clear()
			for (var i = 0; i < nodes.length; i++) {
				var n = nodes[i]
				if (n.nodeType === Node.TEXT_NODE) {
					var parent = n.parentElement
					if (parent && parent.childNodes.length > 1 && tryTranslateElement(parent)) {
						continue
					}
					translateNode(n)
				} else {
					translateTree(n)
				}
			}
		}
		var observer = new MutationObserver(function (mutations) {
			for (var i = 0; i < mutations.length; i++) {
				var mu = mutations[i]
				if (mu.type === 'characterData') pending.add(mu.target)
				else if (mu.type === 'attributes') translateAttrs(mu.target)
				else for (var j = 0; j < mu.addedNodes.length; j++) pending.add(mu.addedNodes[j])
			}
			if (!scheduled && pending.size) {
				scheduled = true
				// 微任务合帧：React 一次渲染触发大量 mutation，批量处理避免逐条翻译
				setTimeout(flush, 0)
			}
		})
		observer.observe(document.documentElement, {
			childList: true, subtree: true, characterData: true,
			attributes: true, attributeFilter: ATTRS,
		})
	}

	bootstrap()
	if (document.readyState === 'loading') {
		document.addEventListener('DOMContentLoaded', function () {
			translateTree(document.body || document.documentElement)
		})
	}
})()
