const apiMessages = {
  invalid_credentials: '用户名或密码不正确。',
  invalid_registration: '请检查身份、组织名称、用户名和密码。',
  username_unavailable: '这个用户名不可用，请换一个。',
  registration_rate_limited: '注册尝试过于频繁，请稍后再试。',
  authentication_required: '登录已失效，请重新登录。',
  forbidden: '当前组织无权执行此操作。',
  not_found: '这条记录不存在或已不可见。',
  invalid_product: '请检查产品名称、版本和说明。',
  invalid_storefront: '请检查专区标题、介绍、图片地址及布局设置。',
  invalid_media: '请选择 JPG、PNG 或 WebP 图片，单张原图最多 5 MB，详情图最多 6 张。',
  invalid_media_reference: '这张图片不属于当前厂商，请重新上传。',
  media_busy: '正在处理其他图片，请稍后重试。',
  media_quota: '本厂商的图片存储额度已满。',
  media_unavailable: '图片存储暂时不可用，请稍后重试。',
  invalid_product_knowledge: '请检查模块、授权范围和资料来源。',
  invalid_requirement: '请检查需求文字或已确认的需求字段。',
  invalid_request: '请检查输入后再试。',
  retail_conflict: '订单状态、订购规则或凭证已变化。请刷新核对后再办理。',
  customer_profile_conflict: '企业名称已变化，或已有同名档案。请刷新核对后再保存。',
  insufficient_service_allowance: '额度不足或低于已申请金额，请核对该合作方的额度。',
  revision_conflict: '项目已被协作方更新，请重新核对后办理。',
  idempotency_conflict: '此请求的内容已变更，请重新核对后提交。',
  invalid_transition: '项目状态已变化，当前操作暂不可办理。',
  quote_expired: '关联报价已过期，请查看最新报价后再办理。',
  organization_link_required: '请选择已关联的组织，或联系维护者建立代理关系。',
  invalid_invite_code: '代理绑定码无效或已过期，请向代理商索取最新邀请码。',
  opportunity_exists: '此项目已记录相同的附加需求，请刷新商机台账查看。',
  dependencies_unavailable: '服务依赖暂不可用，请稍后重试。',
  model_unavailable: 'AI 服务暂不可用，请稍后重试。',
  model_response_error: 'AI 未返回可用结果，请调整需求或重试。',
  custom_ai_requires_https: '请通过 HTTPS 打开工作台后再使用自定义 API。',
  invalid_custom_ai_config: '请检查自定义 API。填写公网 HTTPS 地址、模型名称和有效的 API Key。',
  custom_ai_unavailable: '暂时无法调用自定义 API。请检查地址、模型和额度，或在设置中切回平台。',
  custom_ai_response_error: '自定义 API 未返回可用结果。请检查 API Key 和模型是否支持流式输出与工具调用。',
  invalid_sheet_request: '表格参数无效，或请求超出本次处理范围。',
  invalid_sheet_cell: '批量编辑包含无效单元格，未保存本次改动。',
  sheet_not_found: '表格不存在或已不可见。',
  sheet_write_forbidden: '当前账号没有表格编辑权限。',
  sheet_revision_conflict: '其他成员已更新表格，请核对后重试。',
  sheet_request_conflict: '同一请求编号已用于不同的表格改动。',
  sheet_request_too_large: '表格请求过大。',
  sheet_storage_unavailable: '表格存储暂不可用，请稍后重试。',
  sheet_search_busy: '表格查找暂时繁忙，请稍后重试。',
  invalid_print_seal: '请上传不超过 6 MiB、边长不超过 4096 像素的 PNG 或 JPG 图片（支持透明公章、白底章或含公章的拍照原图）。',
  print_seal_required: '请先上传公章，再设置用章权限。',
  print_stamp_forbidden: '当前公章已移除，或账号没有用章权限。请刷新后重试。',
  business_rows_changed: '部分记录已变更或不可见，请刷新表格后重试。',
  print_customers_changed: '部分客户已变更或不可见。请刷新客户列表后重试。',
  print_request_conflict: '业务数据或用章设置已发生变化，请重新打开打印预览。',
}

export class ApiError extends Error {
  constructor(status, code, fallback) {
    super(apiMessages[code] || fallback || `请求失败（${status}），请稍后重试。`)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export async function requestApi(path, { method = 'GET', token, body, file, asBlob = false, signal, timeout = 12000 } = {}) {
  const headers = { Accept: 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (file) headers['Content-Type'] = 'application/octet-stream'
  const deadline = AbortSignal.timeout(timeout)
  const requestSignal = signal ? AbortSignal.any([signal, deadline]) : deadline

  let response, envelope
  try {
    response = await fetch(path, {
      method,
      headers,
      body: file ?? (body === undefined ? undefined : JSON.stringify(body)),
      signal: requestSignal,
      cache: 'no-store',
      redirect: 'error',
    })
    if (asBlob && response.ok) return await response.blob()
    envelope = await response.json().catch((error) => {
      if (requestSignal.aborted) throw error
      return null
    })
  } catch (error) {
    if (signal?.aborted) throw error
    const message = deadline.aborted ? '请求超时，请确认结果后再重试。' : '无法连接后端，请确认 Go 服务已启动。'
    throw new ApiError(0, '', message)
  }

  if (!response.ok) {
    const fallback = response.status >= 500 && !envelope ? '无法连接后端，请确认 Go 服务已启动。' : undefined
    throw new ApiError(response.status, envelope?.message, fallback)
  }
  if (envelope?.code !== response.status || !Object.hasOwn(envelope, 'data')) {
    throw new ApiError(response.status, '', '服务返回了无法识别的数据，请检查后端配置。')
  }
  return envelope.data
}
