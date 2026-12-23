package domain

var (
	// ErrKipitid is a friend request or a block kipitid, which holds them, didn't take.
	ErrKipitid = Coded(ErrUnavailable, "kipitid_failed", "kipitid didn't take the change: try again")
	// ErrFriendsNeedKipitid is a friend request with an account made here and never linked to kipitid.
	ErrFriendsNeedKipitid = Coded(ErrConflict, "friends_need_kipitid", "only accounts linked to kipitid can be friends")
)
