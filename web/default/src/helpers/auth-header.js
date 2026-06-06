import { getStoredToken } from '../context/Auth';

export function authHeader() {
    let token = getStoredToken();
    if (token) {
        return { 'Authorization': 'Bearer ' + token };
    } else {
        return {};
    }
}
