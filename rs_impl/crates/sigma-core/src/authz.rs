//! Authorization policy.
//!
//! Global admins can do everything. Inside a namespace the role matrix follows
//! the Go implementation: owners manage members and everything else,
//! maintainers push and configure daemons, readers only read.

use crate::model::{NamespaceRole, User, UserRole};

/// Action being authorized.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Action {
    Read,
    Write,
    Delete,
    ManageMembers,
    ManageDaemons,
}

impl Action {
    pub fn as_str(self) -> &'static str {
        match self {
            Action::Read => "read",
            Action::Write => "write",
            Action::Delete => "delete",
            Action::ManageMembers => "manage_members",
            Action::ManageDaemons => "manage_daemons",
        }
    }
}

/// Check whether a user may perform `action` on a namespace with `role`.
///
/// `role` is `None` when the user is not a member. Public namespaces may be
/// read by anyone; the caller decides whether anonymous access is allowed and
/// passes [`Action::Read`].
pub fn can(role: Option<NamespaceRole>, user: Option<&User>, action: Action) -> bool {
    if user.is_some_and(|user| user.role == UserRole::Admin) {
        return true;
    }
    matches!(
        (role, action),
        (Some(NamespaceRole::Admin), _)
            | (
                Some(NamespaceRole::Manager),
                Action::Read | Action::Write | Action::Delete | Action::ManageDaemons
            )
            | (Some(NamespaceRole::Reader), Action::Read)
            | (None, Action::Read)
    )
}

/// Check whether a user may read a namespace given its visibility.
pub fn can_read_namespace(
    visibility: crate::model::Visibility,
    role: Option<NamespaceRole>,
    user: Option<&User>,
) -> bool {
    if can(role, user, Action::Read) {
        return true;
    }
    visibility == crate::model::Visibility::Public
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::model::{UserRole, UserStatus};

    fn user(role: UserRole) -> User {
        User {
            id: "u".into(),
            username: "u".into(),
            password: None,
            email: None,
            password_change_required: false,
            last_login: 0,
            status: UserStatus::Active,
            role,
            namespace_limit: 0,
            namespace_count: 0,
            created_at: 0,
            updated_at: 0,
        }
    }

    #[test]
    fn owner_and_admin_can_everything() {
        for action in [
            Action::Read,
            Action::Write,
            Action::Delete,
            Action::ManageMembers,
            Action::ManageDaemons,
        ] {
            assert!(can(Some(NamespaceRole::Admin), None, action));
            assert!(can(None, Some(&user(UserRole::Admin)), action));
        }
    }

    #[test]
    fn manager_cannot_manage_members() {
        assert!(can(
            Some(NamespaceRole::Manager),
            None,
            Action::ManageDaemons
        ));
        assert!(!can(
            Some(NamespaceRole::Manager),
            None,
            Action::ManageMembers
        ));
    }

    #[test]
    fn readers_only_read() {
        assert!(can(Some(NamespaceRole::Reader), None, Action::Read));
        assert!(!can(Some(NamespaceRole::Reader), None, Action::Write));
    }
}
