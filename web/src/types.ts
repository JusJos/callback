// What the server sends: mirrors server/internal/store.

export type Status = 'applied' | 'assessment' | 'interview' | 'offer' | 'rejected' | 'withdrawn' | 'update'

export interface Application {
  id: number
  company_id: number
  company: string
  domain: string
  logo: string
  company_kind: string
  role: string
  role_type: string
  job_id: string
  source: string
  stage: Status
  status: Status
  applied_on: string
  last_mail_at: string | null
  heard_back: boolean
  manual: boolean
  salary: string
  location: string
  work_mode: string
  referral: string
  recruiter: string
  job_url: string
  notes: string
  waiting_days: number
  ghosted: boolean
  next_interview?: string
  updated_at: string
}

export interface TimelineItem {
  at: string
  kind: 'mail' | 'interview' | 'event'
  status: string
  title: string
  detail: string
  mail_id?: string
  sender?: string
  on_calendar?: boolean
}

export interface Company {
  id: number
  name: string
  domain: string
  kind: string
  size: string
  industry: string
  logo: string
  applications: number
  open: number
  interviews: number
  offers: number
  rejected: number
  last_at: string
}

export interface Week {
  start: string
  goal: number
  done: number
  days: number[]
  streak: number
  best: number
}

export interface Dashboard {
  total: number
  open: number
  waiting: number
  interviews: number
  interviewing: number
  assessing: number
  offers: number
  rejected: number
  ghosted: number
  response_rate: number
  funnel: { label: string; count: number }[]
  week: Week
  upcoming: Application[]
  recent: Application[]
  questions: number
  nudges: number
  last_mail: string | null
  checked: string | null
  replied: number
  reply_every: number
  days_to_reply: number
  moved_on: number
  last7: number
  prev7: number
  since_last: number
  nudge_days: number
  works: Lead | null
  cold: Lead | null
}

/** A source or kind of role, against how you do overall. */
export interface Lead {
  by: 'source' | 'role'
  name: string
  applied: number
  replied: number
  times: number
}

export interface Group {
  name: string
  applied: number
  heard_back: number
  interviews: number
  offers: number
  rejected: number
  response_rate: number
}

export interface Stats {
  by_role_type: Group[]
  by_company_kind: Group[]
  by_company_size: Group[]
  by_source: Group[]
  by_industry: Group[]
  top_companies: Group[]
  weekly: { start: string; applied: number; replies: number }[]
  days_to_reply: number
  days_to_reject: number
  total: number
}

export interface AppChoice {
  id: number
  role: string
  applied_on: string
  status: string
}

export interface Question {
  id: number
  kind: 'company' | 'role' | 'which' | 'time'
  choices: string[] | AppChoice[] | { guess: string }
  created_at: string
  application_id?: number
  company?: string
  role?: string
  mail?: { id: string; received_at: string; status: string; subject: string; sender: string; snippet: string; headline: string; gist: string }
  suggest: string[]
}

/** One mail as the timeline shows it: what happened in a line, and the sentence that says it. */
export interface MailItem {
  id: string
  at: string
  status: string
  headline: string
  gist: string
  subject: string
  sender: string
  application_id?: number
  company_id?: number
  company?: string
  domain?: string
  logo?: string
  role?: string
  /** why it isn't in your job list: parser, alert, rule, you */
  left_out?: string
  has_text: boolean
}

export interface MailFull extends MailItem {
  text: string
}

export interface Suggestions {
  roles: string[]
  companies: string[]
}

export interface Settings {
  weekly_goal: number
  nudge_days: number
  ghost_days: number
  scan_since: string
}

export interface Passkey {
  id: string
  name: string
  created_at: string
  last_used: string | null
}

export interface Key {
  id: number
  name: string
  created_at: string
  last_used: string | null
}

export type AppInput = Partial<{
  company: string
  role: string
  source: string
  status: string
  applied_on: string
  job_id: string
  salary: string
  location: string
  work_mode: string
  referral: string
  recruiter: string
  job_url: string
  notes: string
  snooze_days: number
}>
