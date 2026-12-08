export type ActivityKind = "created" | "changed" | "deleted";

export type ActivityRow = {
  id: number;
  area: string;
  record_type: string;
  record_id: number;
  action: string;
  kind: ActivityKind;
  fields: string[];
  values: ActivityValueRow[];
  title: string;
  count: number;
  group: string;
  signed_in_as: PersonRef | null;
  first_at: string;
  created_at: string;
};

export type ActivityValueRow = {
  field: string;
  before: string;
  after: string;
};

export type ChangeAction = "created" | "updated" | "deactivated" | "activated" | "password" | "email" | "profile";

export type ChangeRow = {
  id: number;
  action: ChangeAction;
  fields: string[];
  before: Record<string, string>;
  after: Record<string, string>;
  actor: PersonRef | null;
  created_at: string;
  ext?: unknown;
};

export type ChangeView = "all" | "access" | "details";

export type ClauseInfo = {
  scope: Scope;
  qualifier: Qualifier;
  attrs?: Record<string, string[]>;
  role?: string;
  binding_id?: number;
};

export type DeactivateResult = {
  ext?: unknown;
};

export type Impersonator = {
  id: number;
  name: string;
};

export type LastSignInFilter = "never" | "idle";

export type MyAccess = {
  subject: Subject;
  root: boolean;
  permissions: Record<string, PermissionAccess>;
  unavailable?: string[];
};

export type Node = {
  i18n: string;
  icon?: string;
  route?: string;
  href?: string;
  children?: Node[];
  permissions?: string[];
};

export type PendingEmail = {
  email: string;
  expires_at: string;
  resend_available_at: string;
  attempts_left: number;
};

export type PermissionAccess = {
  scope: Scope;
  qualifier: Qualifier;
  clauses: ClauseInfo[];
};

export type PersonRef = {
  id: number;
  name: string;
};

export type PreferencesResponse = {
  preferences: unknown;
};

export type ProfileResponse = {
  id: number;
  login: string;
  name: string;
  email: string;
  phone: string;
  locale: string;
  created_at: string;
  pending_email: PendingEmail | null;
};

export type Qualifier = "own" | "own_location" | "all";

export type Scope = {
  level: string;
  id?: number;
};

export type SessionItem = {
  id: number;
  device: string;
  ip: string;
  opened_by: PersonRef | null;
  current: boolean;
  last_used_at: string;
  expires_at: string;
  created_at: string;
};

export type SessionList = {
  sessions: SessionItem[];
};

export type SessionResponse = {
  user: unknown;
  expires_at: string;
  impersonator?: Impersonator | null;
  access: MyAccess;
  navigation?: Node[];
  preferences?: unknown;
};

export type SignInEvent = "signed_in" | "wrong_password" | "locked_out" | "refused_inactive" | "signed_in_as" | "unlocked" | "signed_out_everywhere" | "session_revoked";

export type SignInRow = {
  id: number;
  event: SignInEvent;
  ip: string;
  device: string;
  actor: PersonRef | null;
  created_at: string;
};

export type SignInView = "all" | "failed";

export type Status = "active" | "locked" | "inactive";

export type Subject = {
  kind: string;
  id: number;
};

export type UnlockResult = {
  unlocked: boolean;
};

export type User = {
  id: number;
  login: string;
  name: string;
  email: string;
  locale: string;
};

export type UserDetail = {
  id: number;
  login: string;
  name: string;
  email: string;
  phone: string;
  locale: string;
  active: boolean;
  status: Status;
  last_sign_in: string | null;
  locked_until: string | null;
  created_at: string;
  ext?: unknown;
};

export type UserRow = {
  id: number;
  login: string;
  name: string;
  email: string;
  phone: string;
  locale: string;
  active: boolean;
  status: Status;
  last_sign_in: string | null;
  locked_until: string | null;
  created_at: string;
  ext?: unknown;
};

export type UserView = "active" | "locked" | "inactive" | "all";

export type ViewCount = {
  key: string;
  count: number;
};
