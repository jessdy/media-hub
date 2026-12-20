import type { Post, PublishTask, StudioStaff } from '@/api/client'

export function accountStaff(accountId: string, staff: StudioStaff) {
  const profile = staff.accounts?.find((a) => a.id === accountId)
  return {
    positioning: profile?.positioning,
    hires: (staff.hires ?? []).filter((hire) => hire.accountId === accountId),
  }
}

export function taskTime(task: PublishTask) {
  return task.finished_at || task.scheduled_at
}

export function accountArticles(accountId: string, posts: Post[], tasks: PublishTask[]) {
  const byPost = new Map<string, PublishTask[]>()
  for (const task of tasks) {
    if (task.account_id !== accountId) continue
    const history = byPost.get(task.post_id) ?? []
    history.push(task)
    byPost.set(task.post_id, history)
  }

  // 同一稿件可投放多个账号。归档不是发布凭证，只认当前账号的成功任务。
  return posts
    .filter((post) => post.platform_fields?.account_id === accountId || byPost.has(post.id))
    .map((post) => {
      const history = (byPost.get(post.id) ?? []).sort((a, b) => Date.parse(taskTime(b)) - Date.parse(taskTime(a)))
      const published = history.find((task) => task.status === 'success')
      const task = published ?? history[0]
      return { post, history, published, task, date: task ? taskTime(task) : post.updated_at }
    })
    .sort((a, b) => Date.parse(b.date) - Date.parse(a.date))
}

export type AccountArticle = ReturnType<typeof accountArticles>[number]
