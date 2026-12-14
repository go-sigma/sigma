//! Domain layer shared by every sigma binary: constants, errors, models,
//! authentication helpers, authorization rules and small utilities.

pub mod auth;
pub mod authz;
pub mod consts;
pub mod error;
pub mod model;
pub mod utils;

pub use error::{ApiError, ErrorBody, Status};
